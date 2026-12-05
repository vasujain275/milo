package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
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

	response, status, code := h.runConversation(r.Context(), userID, accessToken, req, library, signals, false)
	if code != "" {
		writeError(w, status, code)
		return
	}
	writeConversationState(w, status, response)
}

func (h *Handler) runConversation(ctx context.Context, userID int64, accessToken string, req conversationTurnRequest, library []libraryItem, signals map[string]int, allowActionFallback bool) (conversation.Response, int, string) {
	query := strings.TrimSpace(req.TitleQuery)
	mediaType := req.TitleType
	intent := parseConversationActionIntent(req.Text)
	if query == "" && intent.title != "" {
		query = intent.title
		mediaType = intent.mediaType
	}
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
	if allowActionFallback && !req.LibraryConsent && (intent.action == "watchlist" || intent.action == "episode_watched") {
		return conversation.Response{
			State:           "completed",
			Reply:           `Turn on “Use my SIMKL library” for this conversation so I can check the exact title and prepare a confirmation.`,
			Recommendations: []conversation.Recommendation{},
		}, http.StatusOK, ""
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
		if req.LibraryConsent && intent.action == "watchlist" && intent.title != "" && normalizeActionTitle(candidate.Title) == normalizeActionTitle(intent.title) && (intent.mediaType == "" || candidate.Type == intent.mediaType) {
			matches := 0
			for _, existing := range candidates {
				if existing.Offer != nil && existing.Offer.Action == "watchlist" {
					matches++
				}
			}
			if matches == 0 {
				var current *string
				for _, item := range library {
					if item.Type == candidate.Type && item.ID == candidate.ID {
						status := item.Status
						current = &status
						break
					}
				}
				candidate.Offer = &conversation.ActionOffer{Action: "watchlist", Status: intent.status, CurrentStatus: current}
			}
		}
		if candidate.Offer != nil {
			candidate.DiscussionOnly = false
		}
		seen[key] = struct{}{}
		candidates = append(candidates, candidate)
	}
	contextEpisodeCandidate := false
	if req.LibraryConsent && intent.action == "episode_watched" && intent.title == "" {
		var ready *libraryItem
		for i := range library {
			item := &library[i]
			if item.Status != "watching" || item.NextWatchState != "ready" || item.NextWatchNumber == nil || item.NextWatchNumbering == nil || !validWatchedEpisodeRequest(watchedEpisodeRequest{Type: item.Type, ID: item.ID, Numbering: *item.NextWatchNumbering, Season: item.NextWatchSeason, Number: *item.NextWatchNumber, Action: "submit"}) {
				continue
			}
			if ready != nil {
				ready = nil
				break
			}
			ready = item
		}
		if ready != nil {
			offer := &conversation.ActionOffer{Action: "episode_watched", Numbering: *ready.NextWatchNumbering, Season: ready.NextWatchSeason, Number: *ready.NextWatchNumber}
			if ready.NextWatchTitle != nil {
				offer.EpisodeTitle = *ready.NextWatchTitle
			}
			appendCandidate(conversation.Candidate{ID: ready.ID, Type: ready.Type, Title: ready.Title, Offer: offer}, false)
			contextEpisodeCandidate = true
		}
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
			appendCandidate(conversation.Candidate{ID: item.ID, Type: item.Type, Title: item.Title, Year: item.Year, Reason: "A SIMKL search result for your request.", Poster: poster, URL: page}, excludeQueriedWatched)
		}
		if intent.action == "watchlist" {
			matches := 0
			for i := range candidates {
				if normalizeActionTitle(candidates[i].Title) == normalizeActionTitle(intent.title) && (intent.mediaType == "" || candidates[i].Type == intent.mediaType) {
					matches++
				}
			}
			if matches != 1 {
				for i := range candidates {
					candidates[i].Offer = nil
				}
			}
		}
	}
	if discoveryErr != nil && !searchAvailable && !contextEpisodeCandidate {
		return conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, http.StatusServiceUnavailable, ""
	}
	var base []recommendationItem
	if !h.config.RecommendationRankerEnabled {
		base = rankRecommendations(discoveryPresentation(discovery), nil, nil, false).Items
	} else {
		base = rankRecommendationsWithCounts(discovery, nil, signals, nil, false).Items
	}
	for _, item := range base {
		poster := safeConversationPoster(item.Poster)
		page := safeConversationURL(&item.URL)
		appendCandidate(conversation.Candidate{ID: item.ID, Type: item.Type, Title: item.Title, Year: item.Year, Reason: item.Reason, Poster: poster, URL: page}, req.LibraryConsent)
	}
	if req.LibraryConsent && intent.action == "episode_watched" {
		matches := 0
		for i := range candidates {
			candidate := &candidates[i]
			for _, item := range library {
				if item.ID != candidate.ID || item.Type != candidate.Type || item.Status != "watching" || item.NextWatchState != "ready" || item.NextWatchNumber == nil || item.NextWatchNumbering == nil {
					continue
				}
				if intent.title != "" && normalizeActionTitle(item.Title) != normalizeActionTitle(intent.title) {
					continue
				}
				if intent.mediaType != "" && item.Type != intent.mediaType {
					continue
				}
				if intent.number > 0 && (*item.NextWatchNumber != intent.number || !sameSeasonValue(item.NextWatchSeason, intent.season)) {
					continue
				}
				candidate.Offer = &conversation.ActionOffer{Action: "episode_watched", Numbering: *item.NextWatchNumbering, Season: item.NextWatchSeason, Number: *item.NextWatchNumber}
				candidate.DiscussionOnly = false
				if item.NextWatchTitle != nil {
					candidate.Offer.EpisodeTitle = *item.NextWatchTitle
				}
				matches++
			}
		}
		if matches != 1 {
			for i := range candidates {
				candidates[i].Offer = nil
			}
		}
	}
	if h.config.RecommendationRankerEnabled {
		candidates = rankConversationCandidates(candidates, signals)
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
	if allowActionFallback && response.State == "completed" && response.Proposal == nil {
		response.Proposal = fallbackConversationAction(req.Request, intent, candidates)
		if response.Proposal != nil {
			response.Reply = conversationActionConfirmation(response.Proposal)
		}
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

func rankConversationCandidates(candidates []conversation.Candidate, signals map[string]int) []conversation.Candidate {
	byID := make(map[string]conversation.Candidate, len(candidates))
	items := make([]discoveryItem, 0, len(candidates))
	ordered := make([]conversation.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Offer != nil {
			ordered = append(ordered, candidate)
			continue
		}
		key := candidate.Type + ":" + candidate.ID
		byID[key] = candidate
		items = append(items, discoveryItem{ID: candidate.ID, Type: candidate.Type, Title: candidate.Title, Year: candidate.Year, Poster: candidate.Poster})
	}
	for _, ranked := range rankCandidates(rankingRequest{Candidates: items, TypeCounts: signals}) {
		key := ranked.Item.Type + ":" + ranked.Item.ID
		candidate := byID[key]
		if ranked.Reason != "" {
			candidate.Reason = ranked.Reason
		} else if candidate.Reason == "" {
			candidate.Reason = "A title from the available results."
		}
		ordered = append(ordered, candidate)
	}
	return ordered
}

func fallbackConversationAction(req conversation.Request, intent conversationActionIntent, candidates []conversation.Candidate) *conversation.ActionProposal {
	if !req.LibraryConsent || (intent.action != "watchlist" && intent.action != "episode_watched") {
		return nil
	}
	var selected *conversation.ActionProposal
	for _, candidate := range candidates {
		if candidate.Offer == nil {
			continue
		}
		offer := candidate.Offer
		if offer.Action != intent.action || (intent.mediaType != "" && candidate.Type != intent.mediaType) || (intent.title != "" && normalizeActionTitle(candidate.Title) != normalizeActionTitle(intent.title)) {
			return nil
		}
		if intent.action == "episode_watched" && intent.number > 0 && (offer.Numbering != "season" || offer.Number != intent.number || !sameSeasonValue(offer.Season, intent.season)) {
			return nil
		}
		if selected != nil {
			return nil
		}
		selected = &conversation.ActionProposal{Candidate: candidate, Offer: *offer}
	}
	return selected
}

func conversationActionConfirmation(proposal *conversation.ActionProposal) string {
	if proposal.Offer.Action == "watchlist" {
		return "I can add " + proposal.Candidate.Title + " to your Watchlist after you confirm."
	}
	target := proposal.Candidate.Title
	if proposal.Offer.EpisodeTitle != "" {
		target += " — " + proposal.Offer.EpisodeTitle
	}
	return "I can mark " + target + " as watched after you confirm."
}

type conversationActionIntent struct {
	action    string
	title     string
	mediaType string
	status    string
	number    int
	season    *int
}

var (
	watchlistActionPattern = regexp.MustCompile(`(?i)^add (?:the )?(?:(movie|show|anime) )?(.+?) to (?:my )?watchlist$`)
	episodeActionPattern   = regexp.MustCompile(`(?i)^mark (?:the )?(?:(movie|show|anime) )?(.+?) (?:s([0-9]{1,3})e([0-9]{1,4})|season ([0-9]{1,3}) episode ([0-9]{1,4})) watched[!?]?$`)
	contextEpisodePattern  = regexp.MustCompile(`(?i)^mark (?:this|the next) episode watched[.!?]?$`)
)

func parseConversationActionIntent(text string) conversationActionIntent {
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), "."))
	if match := watchlistActionPattern.FindStringSubmatch(text); match != nil {
		return conversationActionIntent{action: "watchlist", mediaType: canonicalConversationType(match[1]), title: strings.TrimSpace(match[2]), status: "plantowatch"}
	}
	if match := episodeActionPattern.FindStringSubmatch(text); match != nil {
		seasonIndex, numberIndex := 3, 4
		if match[3] == "" {
			seasonIndex, numberIndex = 5, 6
		}
		season, _ := strconv.Atoi(match[seasonIndex])
		number, _ := strconv.Atoi(match[numberIndex])
		return conversationActionIntent{action: "episode_watched", mediaType: canonicalConversationType(match[1]), title: strings.TrimSpace(match[2]), number: number, season: &season}
	}
	if contextEpisodePattern.MatchString(text) {
		return conversationActionIntent{action: "episode_watched"}
	}
	return conversationActionIntent{}
}

func canonicalConversationType(value string) string {
	switch strings.ToLower(value) {
	case "movie":
		return "movie"
	case "show":
		return "show"
	case "anime":
		return "anime"
	default:
		return ""
	}
}

func normalizeActionTitle(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}

func sameSeasonValue(actual, requested *int) bool {
	if actual == nil || requested == nil {
		return actual == nil && requested == nil
	}
	return *actual == *requested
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
