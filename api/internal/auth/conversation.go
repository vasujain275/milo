package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

const conversationRequestLimit = 16 << 10

type conversationTurnRequest struct {
	conversation.Request
	TitleQuery string `json:"title_query,omitempty"`
	TitleType  string `json:"title_type,omitempty"`
	TurnID     string `json:"turn_id,omitempty"`
}

func (h *Handler) ConversationTurn(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, conversationRequestLimit)
	var req conversationTurnRequest
	if decodeBody(r, &req) != nil {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}
	query := strings.TrimSpace(req.TitleQuery)
	mediaType := req.TitleType
	if query != "" {
		if len(query) < 2 || len(query) > 120 || (mediaType != "" && !validSearchType(mediaType)) {
			writeError(w, http.StatusBadRequest, "invalid_conversation_request")
			return
		}
	} else if mediaType != "" {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}
	if err := conversation.ValidateRequest(req.Request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}

	tx, userID, _, accessToken, err := h.beginLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	var library []libraryItem
	var signals = make(map[string]int)
	if req.LibraryConsent {
		var snapshot librarySnapshot
		snapshot, err = readLibrarySnapshot(r.Context(), tx, userID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
		library = snapshot.Items
		for _, item := range library {
			if item.Status == "completed" || item.Status == "watching" {
				signals[item.Type]++
			}
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}

	response, status, code := h.runConversation(r.Context(), userID, accessToken, req, library, signals)
	if code != "" {
		writeError(w, status, code)
		return
	}
	writeConversationState(w, status, response)
}

func (h *Handler) runConversation(ctx context.Context, userID int64, accessToken string, req conversationTurnRequest, library []libraryItem, signals map[string]int) (conversation.Response, int, string) {
	query := strings.TrimSpace(req.TitleQuery)
	mediaType := req.TitleType
	if query != "" && mediaType == "" {
		mediaType = "all"
	}
	if h.conversation == nil || !h.conversationEnabled {
		return conversation.Response{State: "disabled", Recommendations: []conversation.Recommendation{}}, http.StatusServiceUnavailable, ""
	}
	release, err := h.conversation.BeginTurn(userID)
	if errors.Is(err, model.ErrDisabled) {
		return conversation.Response{State: "disabled", Recommendations: []conversation.Recommendation{}}, http.StatusServiceUnavailable, ""
	}
	if errors.Is(err, conversation.ErrBusy) {
		return conversation.Response{}, http.StatusConflict, "conversation_busy"
	}
	if errors.Is(err, conversation.ErrRateLimited) {
		return conversation.Response{}, http.StatusTooManyRequests, "conversation_rate_limited"
	}
	if err != nil {
		return conversation.Response{}, http.StatusServiceUnavailable, "conversation_unavailable"
	}
	defer release()

	if isConversationCancel(req.Text) {
		response, runErr := h.conversation.Run(ctx, userID, req.Request, nil, nil)
		if runErr != nil {
			return conversation.Response{}, http.StatusBadRequest, "invalid_conversation_request"
		}
		return response, http.StatusOK, ""
	}

	discovery, discoveryErr := h.discoverySnapshot(ctx)
	candidates := make([]conversation.Candidate, 0, maxConversationCandidates)
	seen := make(map[string]struct{}, maxConversationCandidates)
	excludeQueriedWatched := req.LibraryConsent && requestsNewTitle(req.Text)
	appendCandidate := func(candidate conversation.Candidate, excludeWatched bool) {
		key := candidate.Type + ":" + candidate.ID
		if _, exists := seen[key]; exists || len(candidates) >= maxConversationCandidates {
			return
		}
		watched := req.LibraryConsent && libraryContainsWatched(library, candidate.Type, candidate.ID)
		if excludeWatched && watched {
			return
		}
		candidate.DiscussionOnly = watched
		seen[key] = struct{}{}
		candidates = append(candidates, candidate)
	}
	searchAvailable := false
	if query != "" {
		key := "conversation:" + mediaType + ":" + strings.ToLower(query)
		results, _, cached := h.catalogCacheGet(key)
		if !cached {
			results, _, err = h.provider.searchTitles(ctx, accessToken, mediaType, query, 1, 5)
			if err != nil {
				var providerErr providerHTTPError
				status := http.StatusServiceUnavailable
				if errors.As(err, &providerErr) && providerErr.status == http.StatusTooManyRequests {
					status = http.StatusTooManyRequests
				}
				return conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, status, ""
			}
			h.catalogCachePut(key, results, false, 5*time.Minute)
		}
		searchAvailable = true
		for _, item := range results {
			poster := safeConversationPoster(item.Poster)
			page := safeConversationURL(item.URL)
			appendCandidate(conversation.Candidate{ID: item.ID, Type: item.Type, Title: item.Title, Year: item.Year, Poster: poster, URL: page}, excludeQueriedWatched)
		}
	}
	if discoveryErr != nil && !searchAvailable {
		return conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, http.StatusServiceUnavailable, ""
	}
	base := rankRecommendations(discovery, nil, nil, false).Items
	for _, item := range base {
		poster := safeConversationPoster(item.Poster)
		page := safeConversationURL(&item.URL)
		appendCandidate(conversation.Candidate{ID: item.ID, Type: item.Type, Title: item.Title, Year: item.Year, Poster: poster, URL: page}, req.LibraryConsent)
	}

	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	response, err := h.conversation.Run(ctx, userID, req.Request, candidates, signals)
	if err != nil {
		if errors.Is(err, conversation.ErrInvalidInput) {
			return conversation.Response{}, http.StatusBadRequest, "invalid_conversation_request"
		}
		return conversation.Response{}, http.StatusServiceUnavailable, "conversation_unavailable"
	}
	switch response.State {
	case "completed", "canceled":
		return response, http.StatusOK, ""
	case "disabled", "unavailable":
		return response, http.StatusServiceUnavailable, ""
	default:
		return response, http.StatusInternalServerError, ""
	}
}

const maxConversationCandidates = 12

func writeConversationState(w http.ResponseWriter, status int, body conversation.Response) {
	if body.Recommendations == nil {
		body.Recommendations = []conversation.Recommendation{}
	}
	writeJSON(w, status, body)
}

func safeConversationPoster(value *string) *string {
	if value == nil {
		return nil
	}
	u, err := url.Parse(strings.TrimSpace(*value))
	if err != nil || u.Scheme != "https" || u.Host != "simkl.in" || !strings.HasPrefix(u.Path, "/posters/") || u.RawQuery != "" || u.Fragment != "" {
		return nil
	}
	copy := u.String()
	return &copy
}

func safeConversationURL(value *string) *string {
	if value == nil {
		return nil
	}
	u, err := url.Parse(strings.TrimSpace(*value))
	if err != nil || u.Scheme != "https" || u.Host != "simkl.com" || u.User != nil || u.Fragment != "" {
		return nil
	}
	copy := u.String()
	return &copy
}

func libraryContainsWatched(library []libraryItem, mediaType, id string) bool {
	for _, item := range library {
		if item.Type == mediaType && item.ID == id && (item.Status == "completed" || item.Status == "watching") {
			return true
		}
	}
	return false
}

func requestsNewTitle(text string) bool {
	text = strings.ToLower(strings.TrimSpace(text))
	for _, phrase := range []string{"new title", "new titles", "something new", "anything new", "new show", "new movie", "new anime", "haven't watched", "have not watched", "not watched", "unwatched"} {
		if strings.Contains(text, phrase) {
			return true
		}
	}
	return false
}

func isConversationCancel(text string) bool {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "cancel", "stop", "never mind", "nevermind", "cancel that":
		return true
	default:
		return false
	}
}
