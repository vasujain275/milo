package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

const conversationRequestLimit = 16 << 10
const maxRatedTitlesForTaste = 20

var discussionReactionPattern = regexp.MustCompile(`(?i)^i (like|love|enjoy|liked|loved|enjoyed|dislike|disliked|hate|hated|do not like|don't like|did not like|didn't like) (it|this|that|this (?:episode|movie|show|anime|title|series)|that (?:episode|movie|show|anime|title|series))[.!?]?$`)

func discussionReaction(text string) string {
	match := discussionReactionPattern.FindStringSubmatch(strings.TrimSpace(text))
	if match == nil {
		return ""
	}
	switch strings.ToLower(match[1]) {
	case "dislike", "disliked", "hate", "hated", "do not like", "don't like", "did not like", "didn't like":
		return "dislike"
	default:
		return "like"
	}
}

type conversationTurnRequest struct {
	conversation.Request
	TitleQuery             string             `json:"title_query,omitempty"`
	TitleType              string             `json:"title_type,omitempty"`
	TurnID                 string             `json:"turn_id,omitempty"`
	NextPickMode           string             `json:"next_pick_mode,omitempty"`
	NextPickRequestID      string             `json:"next_pick_request_id,omitempty"`
	UseLibraryEvidence     bool               `json:"use_library_evidence,omitempty"`
	Discussion             *discussionRequest `json:"discussion,omitempty"`
	NextPick               *nextPickRequest   `json:"next_pick,omitempty"`
	discussionLibraryFresh bool
	threadID               uuid.UUID
	httpRequest            *http.Request
}

type nextPickRequest struct {
	Genre           string `json:"genre,omitempty"`
	MediaType       string `json:"media_type,omitempty"`
	UseTasteProfile bool   `json:"use_taste_profile,omitempty"`
}

func (req conversationTurnRequest) nextPickIntent() (*nextPickRequest, bool) {
	if req.NextPick != nil {
		return req.NextPick, true
	}
	// Structured search and discussion fields own the turn when present; an
	// exact phrase in free text must not override validated request fields.
	if req.Discussion != nil || strings.TrimSpace(req.TitleQuery) != "" || req.TitleType != "" {
		return nil, false
	}
	text := strings.ToLower(strings.TrimSpace(req.Text))
	text = strings.TrimRight(text, ".!? ")
	switch text {
	case "what next", "what should i watch next", "what should i watch", "what do you recommend next", "recommend something to watch next":
		return &nextPickRequest{}, true
	default:
		return nil, false
	}
}

func shouldLoadConversationTaste(req conversationTurnRequest) bool {
	if pick, isNextPick := req.nextPickIntent(); isNextPick {
		return pick.UseTasteProfile
	}
	return true
}

func validateNextPick(req conversationTurnRequest) error {
	if req.NextPickMode != "" && req.NextPickMode != "ai" {
		return conversation.ErrInvalidInput
	}
	if _, isNextPick := req.nextPickIntent(); isNextPick && req.NextPickMode == "ai" && req.NextPickRequestID != "" {
		if requestID, err := uuid.Parse(req.NextPickRequestID); err != nil || requestID == uuid.Nil {
			return conversation.ErrInvalidInput
		}
	}
	if req.NextPick == nil {
		return nil
	}
	if strings.TrimSpace(req.TitleQuery) != "" || req.TitleType != "" || req.Discussion != nil {
		return conversation.ErrInvalidInput
	}
	if req.NextPick.Genre != "" {
		genre, ok := tonightGroupGenre(req.NextPick.Genre)
		if !ok {
			return conversation.ErrInvalidInput
		}
		req.NextPick.Genre = genre
	}
	if req.NextPick.MediaType != "" && !containsTonightString(tonightMediaTypes, req.NextPick.MediaType) {
		return conversation.ErrInvalidInput
	}
	return nil
}

func nextPickState(reply string, recommendations []conversation.Recommendation) string {
	if len(recommendations) == 1 {
		return "pick"
	}
	if reply == nextPickNoFitReply {
		return "no_fit"
	}
	return "uncertain"
}

func recheckNextPickTaste(r *http.Request, tx *sql.Tx, userID int64, role string, req conversationTurnRequest, response *conversation.Response) error {
	pick, isNextPick := req.nextPickIntent()
	if !isNextPick || !pick.UseTasteProfile || len(response.Recommendations) == 0 {
		return nil
	}
	current, enabled, err := loadTasteSignals(r, tx, userID, role)
	if err != nil {
		return err
	}
	if !enabled {
		response.Reply = nextPickUncertainReply
		response.Recommendations = []conversation.Recommendation{}
		return nil
	}
	reason := response.Recommendations[0].Reason
	const savedPrefix = "Matches a saved "
	if !strings.HasPrefix(reason, savedPrefix) || !strings.HasSuffix(reason, " preference.") {
		return nil
	}
	wanted := canonicalGenre(strings.TrimSuffix(strings.TrimPrefix(reason, savedPrefix), " preference."))
	for _, signal := range current {
		if signal.Kind == "genre" && signal.Polarity == "like" && canonicalGenre(signal.Value) == wanted && (signal.Source == "user_explicit" || signal.Source == "user_correction" || signal.Source == "confirmed_inference") {
			return nil
		}
	}
	response.Reply = nextPickUncertainReply
	response.Recommendations = []conversation.Recommendation{}
	return nil
}

const (
	nextPickNoFitReply     = "I couldn’t find a match in the available titles. Would you like to try another genre or media type?"
	nextPickUncertainReply = "Tell me a genre or media type, or turn on Taste Memory if you want me to use saved preferences."
)

type discussionRequest struct {
	Type    string             `json:"type"`
	Title   string             `json:"title"`
	Year    *int               `json:"year,omitempty"`
	Episode *discussionEpisode `json:"episode,omitempty"`
}

type discussionEpisode struct {
	Numbering string `json:"numbering"`
	Season    *int   `json:"season,omitempty"`
	Number    int    `json:"number"`
}

type discussionContext struct {
	Key          string
	Title        string
	Year         *int
	Progress     string
	Episode      *discussionEpisode
	Evidence     string
	SpoilerScope string
	SpoilersOK   bool
}

func (h *Handler) ConversationTurn(w http.ResponseWriter, r *http.Request) {
	parentContext := r.Context()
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
	if validateDiscussionRequest(req) != nil {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}
	if validateNextPick(req) != nil {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}
	if err := conversation.ValidateRequest(req.Request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_conversation_request")
		return
	}
	route := conversationRoute(req, false)
	_, isNextPick := req.nextPickIntent()
	var tonightIntentStarted time.Time
	if req.NextPickMode == "ai" && isNextPick && route.Intent == instructionRecommendation {
		tonightIntentStarted = time.Now()
	}
	if req.NextPickMode == "ai" && isNextPick && req.NextPickRequestID == "" {
		writeError(w, http.StatusBadRequest, "next_pick_request_id_required")
		return
	}
	requestContext, cancelRequest := instructionRequestContext(r.Context(), route)
	if req.NextPickMode == "ai" && isNextPick {
		cancelRequest()
		requestContext, cancelRequest = context.WithTimeout(r.Context(), tonightAIRequestTimeout)
	}
	defer cancelRequest()
	r = r.WithContext(withInstructionReadBudget(requestContext))

	tx, userID, role, accessToken, err := h.beginLibrarySession(r)
	if err != nil {
		if writeConversationCanceledIfDone(w, r) {
			return
		}
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	if route.RequiresModel && !h.AIWorkflowsAvailable() {
		capability := h.AIWorkflowsCapability()
		if req.NextPickMode == "ai" && isNextPick && route.Intent == instructionRecommendation {
			h.recommendationTelemetry.recordTonightAIRequest(string(capability), time.Since(tonightIntentStarted), 0, false, 0, 0, false, false)
		}
		writeConversationState(w, http.StatusServiceUnavailable, conversation.Response{State: conversationStateForCapability(capability), Recommendations: []conversation.Recommendation{}})
		return
	}
	if req.NextPickMode == "ai" && isNextPick {
		if capability := h.TonightAICapability(); capability != TonightAIAvailable {
			if route.Intent == instructionRecommendation {
				h.recommendationTelemetry.recordTonightAIRequest(string(capability), time.Since(tonightIntentStarted), 0, false, 0, 0, false, false)
			}
			failed := conversationResponseFromTonightAI(conversation.Response{State: "completed", Recommendations: []conversation.Recommendation{}}, tonightAIErrorResponse(string(capability)), uuid.Nil)
			writeConversationState(w, http.StatusServiceUnavailable, failed)
			return
		}
	}
	req.httpRequest = r
	var library []libraryItem
	var signals = make(map[string]int)
	var taste []tasteSignal
	var feedback []directFeedbackSignal
	var tasteEnabled, libraryFresh bool
	_, isNextPick = req.nextPickIntent()
	needsAccountContext := (req.LibraryConsent || (req.Discussion == nil && (h.config.RecommendationRankerEnabled || isNextPick))) && route.Intent != instructionClarify && route.Intent != instructionCancel && route.Intent != instructionUnsupported
	if needsAccountContext {
		err = runInstructionEvidence(r.Context(), func(ctx context.Context) error {
			if req.LibraryConsent {
				snapshot, readErr := readLibrarySnapshot(ctx, tx, userID)
				if readErr != nil {
					return readErr
				}
				library = snapshot.Items
				libraryFresh = librarySnapshotFresh(snapshot, h.now())
				req.discussionLibraryFresh = libraryFresh && discussionLibrarySnapshotFresh(snapshot.LastSuccessAt, h.now())
				for _, item := range library {
					if item.Status == "completed" || item.Status == "watching" {
						signals[item.Type]++
					}
				}
			}
			if req.Discussion == nil {
				if shouldLoadConversationTaste(req) && (h.config.RecommendationRankerEnabled || isNextPick) {
					loadedTaste, enabled, readErr := loadTasteSignals(r.WithContext(ctx), tx, userID, role)
					if readErr != nil {
						return readErr
					}
					taste, tasteEnabled = loadedTaste, enabled
				}
				if h.config.RecommendationRankerEnabled || isNextPick {
					loadedFeedback, readErr := loadDirectFeedbackSignals(ctx, tx, userID, h.now())
					if readErr != nil {
						return readErr
					}
					feedback = loadedFeedback
				}
			}
			return nil
		})
		if err != nil {
			if writeConversationCanceledIfDone(w, r) {
				return
			}
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		if writeConversationCanceledIfDone(w, r) {
			return
		}
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}

	response, status, code := h.runConversation(r.Context(), userID, accessToken, req, library, signals, taste, feedback, tasteEnabled, libraryFresh, false)
	if parentContext.Err() != nil {
		writeConversationState(w, http.StatusServiceUnavailable, conversation.Response{State: "canceled", Recommendations: []conversation.Recommendation{}})
		return
	}
	if req.NextPickMode == "ai" && isNextPick && errors.Is(r.Context().Err(), context.DeadlineExceeded) {
		timeout := conversationResponseFromTonightAI(conversation.Response{State: "completed", Recommendations: []conversation.Recommendation{}}, tonightAIErrorResponse("timeout"), uuid.Nil)
		writeConversationState(w, http.StatusServiceUnavailable, timeout)
		return
	}
	if code != "" {
		writeError(w, status, code)
		return
	}
	impressionTx, finishUserID, finishRole, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	if finishUserID != userID || finishRole != role {
		if impressionTx != nil {
			_ = impressionTx.Rollback()
		}
		h.writeLibraryAuthError(w, errSessionInvalid)
		return
	}
	defer func() { _ = impressionTx.Rollback() }()
	if err := recheckNextPickTaste(r, impressionTx, userID, role, req, &response); err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	if response.State == "completed" && response.NextPickSource != "ai" && len(response.Recommendations) > 0 {
		fingerprint := sha256.Sum256([]byte(uuid.NewString()))
		if err := persistConversationImpression(r.Context(), impressionTx, userID, role, fingerprint[:], response.Recommendations); err != nil {
			writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
			return
		}
	}
	if err := impressionTx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "conversation_unavailable")
		return
	}
	if _, isNextPick := req.nextPickIntent(); isNextPick {
		writeJSON(w, status, struct {
			conversation.Response
			NextPickState string `json:"next_pick_state"`
		}{Response: response, NextPickState: nextPickState(response.Reply, response.Recommendations)})
		return
	}
	writeConversationState(w, status, response)
}

func validateDiscussionRequest(req conversationTurnRequest) error {
	if req.Discussion == nil {
		return nil
	}
	discussion := req.Discussion
	if strings.TrimSpace(req.TitleQuery) != "" || req.TitleType != "" || len(strings.TrimSpace(discussion.Title)) < 2 || len(discussion.Title) > 120 || !validSearchType(discussion.Type) || discussion.Type == "all" {
		return conversation.ErrInvalidInput
	}
	if discussion.Year != nil && (*discussion.Year < 1800 || *discussion.Year > 9999) {
		return conversation.ErrInvalidInput
	}
	if discussion.Episode == nil {
		return nil
	}
	episode := discussion.Episode
	if episode.Number < 1 || episode.Number > 10000 {
		return conversation.ErrInvalidInput
	}
	switch discussion.Type {
	case "show":
		if episode.Numbering != "season" || episode.Season == nil || *episode.Season < 1 || *episode.Season > 1000 {
			return conversation.ErrInvalidInput
		}
	case "anime":
		if episode.Numbering != "absolute" || episode.Season != nil {
			return conversation.ErrInvalidInput
		}
	default:
		return conversation.ErrInvalidInput
	}
	return nil
}

func (h *Handler) runDiscussion(ctx context.Context, accessToken string, req conversationTurnRequest, library []libraryItem) (conversation.Response, int, string) {
	ctx = withInstructionReadBudget(ctx)
	discussion := req.Discussion
	if err := takeInstructionRead(ctx, instructionReadTitleSearch); err != nil {
		return conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, http.StatusServiceUnavailable, ""
	}
	matches, hasMore, err := h.exactDiscussionMatches(ctx, accessToken, discussion)
	if err != nil {
		if ctx.Err() != nil {
			return canceledConversationResponse()
		}
		status := http.StatusServiceUnavailable
		var providerErr providerHTTPError
		if errors.As(err, &providerErr) && providerErr.status == http.StatusTooManyRequests {
			status = http.StatusTooManyRequests
		}
		return conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, status, ""
	}
	if len(matches) != 1 || hasMore {
		reply := "I couldn’t identify one exact title. Add its release year or clarify which version you mean."
		if len(matches) > 1 {
			reply = "I found more than one matching version. Add its release year or clarify which version you mean."
		}
		return completedDiscussion(reply), http.StatusOK, ""
	}
	title := matches[0]
	discussionContext := &discussionContext{Key: title.Type + ":" + title.ID, Title: title.Title, Year: title.Year, Progress: "unknown", SpoilerScope: "title_turn", SpoilersOK: req.SpoilersAllowed}
	item, owned := libraryItemByID(library, title.Type, title.ID)
	if req.LibraryConsent && owned && req.discussionLibraryFresh && item.Status == "completed" {
		discussionContext.Progress, discussionContext.Evidence = "complete", "account_library_completed"
	} else if req.LibraryConsent && owned && item.Status == "watching" && discussion.Episode != nil && req.discussionLibraryFresh {
		episode := discussion.Episode
		watch := watchedEpisodeRequest{Type: title.Type, ID: title.ID, Numbering: episode.Numbering, Season: episode.Season, Number: episode.Number}
		if err := takeInstructionRead(ctx, instructionReadEpisodeVerification); err != nil {
			return conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, http.StatusServiceUnavailable, ""
		}
		watched, _, err := h.provider.verifyWatchedEpisode(ctx, accessToken, watch)
		if err == nil && watched {
			discussionContext.Progress, discussionContext.Episode, discussionContext.Evidence = "partial", episode, "account_provider_episode_watch"
		}
	}
	if req.SpoilersAllowed {
		discussionContext.Progress = "user_authorized_spoilers"
	}
	reply := "I found a matching title. What have you reached so far? I’ll keep the conversation within that point."
	if reaction := discussionReaction(req.Text); reaction == "like" {
		reply = "Glad you enjoyed it. What stood out to you?"
	} else if reaction == "dislike" {
		reply = "Sorry it didn’t land for you. What didn’t work for you?"
	} else if discussionContext.Progress == "complete" {
		reply = "Your library shows the title as complete. What stood out to you?"
	} else if discussionContext.Progress == "partial" {
		reply = "I verified that episode as watched. What did you think of it?"
	} else if req.SpoilersAllowed {
		reply = "I found a matching title. What would you like to discuss?"
	}
	return completedDiscussion(reply), http.StatusOK, ""
}

func (h *Handler) exactDiscussionMatches(ctx context.Context, accessToken string, discussion *discussionRequest) ([]catalogTitle, bool, error) {
	cacheKey := "discussion:" + discussion.Type + ":" + strings.ToLower(strings.TrimSpace(discussion.Title))
	results, hasMore, cached := h.catalogCacheGet(cacheKey)
	if !cached {
		var err error
		results, hasMore, err = h.provider.searchTitles(ctx, accessToken, discussion.Type, strings.TrimSpace(discussion.Title), 1, 5)
		if err != nil {
			return nil, false, err
		}
		h.catalogCachePut(cacheKey, results, hasMore, 5*time.Minute)
	}
	matches := make([]catalogTitle, 0, len(results))
	for _, result := range results {
		if result.Type == discussion.Type && normalizeActionTitle(result.Title) == normalizeActionTitle(discussion.Title) && (discussion.Year == nil || (result.Year != nil && *result.Year == *discussion.Year)) {
			matches = append(matches, result)
		}
	}
	return matches, hasMore, nil
}

func completedDiscussion(reply string) conversation.Response {
	return conversation.Response{State: "completed", Reply: reply, Recommendations: []conversation.Recommendation{}}
}

func libraryItemByID(library []libraryItem, mediaType, id string) (libraryItem, bool) {
	for _, item := range library {
		if item.Type == mediaType && item.ID == id {
			return item, true
		}
	}
	return libraryItem{}, false
}

func discussionLibrarySnapshotFresh(successAt *time.Time, now time.Time) bool {
	return successAt != nil && !successAt.After(now) && now.Sub(*successAt) <= 30*time.Minute
}

func persistConversationImpression(ctx context.Context, tx *sql.Tx, userID int64, role string, fingerprint []byte, recommendations []conversation.Recommendation) error {
	impressionID, requestID := uuid.New(), uuid.New()
	cards := make([]recommendationImpressionCard, 0, len(recommendations))
	for position := range recommendations {
		recommendation := &recommendations[position]
		itemID, err := strconv.ParseInt(recommendation.ID, 10, 64)
		if err != nil || itemID <= 0 || !recommendationMediaType(recommendation.Type) {
			return errors.New("invalid conversation recommendation identity")
		}
		cardID := uuid.New()
		card, err := json.Marshal(struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		}{recommendation.Type, recommendation.ID})
		if err != nil {
			return err
		}
		recommendation.CandidateImpressionID = cardID.String()
		cards = append(cards, recommendationImpressionCard{ID: cardID, MediaType: recommendation.Type, ItemID: itemID, Position: int16(position), Card: card})
	}
	return createRecommendationImpression(ctx, tx, userID, role, "chat", impressionID, requestID, fingerprint, nil, false, json.RawMessage(`{}`), json.RawMessage(`{}`), cards)
}

func conversationRoute(req conversationTurnRequest, allowActionFallback bool) instructionRoute {
	if req.NextPick != nil {
		return instructionRoute{Intent: instructionRecommendation}
	}
	if req.Discussion != nil {
		return instructionRoute{Intent: instructionDiscussion}
	}
	if strings.TrimSpace(req.TitleQuery) != "" || req.TitleType != "" {
		return instructionRoute{Intent: instructionOrdinaryConversation, RequiresModel: true}
	}
	if question := conversationClarification(req); question != "" {
		return instructionRoute{Intent: instructionClarify}
	}
	if isConversationCancel(req.Text) {
		return instructionRoute{Intent: instructionCancel, RequiresModel: true}
	}
	if _, ok := req.nextPickIntent(); ok {
		return instructionRoute{Intent: instructionRecommendation}
	}
	if allowActionFallback {
		switch parseConversationActionIntent(req.Text).action {
		case "watchlist":
			return instructionRoute{Intent: instructionWatchlistProposal, RequiresModel: req.LibraryConsent}
		case "episode_watched":
			return instructionRoute{Intent: instructionEpisodeWatchedProposal, RequiresModel: req.LibraryConsent}
		}
	}
	if allowActionFallback {
		if _, ok := parseTasteStatement(req.Text); ok {
			return instructionRoute{Intent: instructionMemoryProposal}
		}
	}
	return instructionRoute{Intent: instructionOrdinaryConversation, RequiresModel: true}
}

func instructionRequestContext(parent context.Context, route instructionRoute) (context.Context, context.CancelFunc) {
	if route.RequiresModel {
		return context.WithTimeout(parent, instructionRequestDeadline)
	}
	return context.WithCancel(parent)
}

func (h *Handler) runConversation(ctx context.Context, userID int64, accessToken string, req conversationTurnRequest, library []libraryItem, signals map[string]int, taste []tasteSignal, feedback []directFeedbackSignal, tasteEnabled, libraryFresh, allowActionFallback bool) (conversation.Response, int, string) {
	result, err := h.runConversationWithPersistence(ctx, userID, accessToken, req, library, signals, taste, feedback, tasteEnabled, libraryFresh, allowActionFallback, nil)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return conversation.Response{State: "canceled", Recommendations: []conversation.Recommendation{}}, http.StatusServiceUnavailable, ""
		}
		if errors.Is(err, conversation.ErrInvalidInput) {
			return conversation.Response{}, http.StatusBadRequest, "invalid_conversation_request"
		}
		return conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, http.StatusServiceUnavailable, "conversation_unavailable"
	}
	return result.Response, result.Status, result.Code
}

func (h *Handler) runConversationWithPersistence(ctx context.Context, userID int64, accessToken string, req conversationTurnRequest, library []libraryItem, signals map[string]int, taste []tasteSignal, feedback []directFeedbackSignal, tasteEnabled, libraryFresh, allowActionFallback bool, persist conversationPersistHook) (conversationResult, error) {
	ctx = withInstructionReadBudget(ctx)
	route := conversationRoute(req, allowActionFallback)
	result, err := runInstructionRoute(ctx, route, h.AIWorkflowsAvailable(), func(ctx context.Context, intent instructionIntent) (instructionDispatchResult[conversationResult], error) {
		var response conversation.Response
		var status int
		var code string
		switch intent {
		case instructionRecommendation:
			pick, _ := req.nextPickIntent()
			if req.NextPickMode == "ai" {
				response = h.runConversationTonightAI(ctx, req, pick)
			} else {
				response = h.runNextPick(ctx, accessToken, req, library, taste, feedback, tasteEnabled, libraryFresh, pick)
				response.NextPickSource = "deterministic"
				response.NextPickStatus = nextPickState(response.Reply, response.Recommendations)
			}
			status = http.StatusOK
		case instructionDiscussion:
			response, status, code = h.runDiscussion(ctx, accessToken, req, library)
		case instructionOrdinaryConversation:
			result, err := h.runOrdinaryConversationFlow(ctx, userID, accessToken, req, library, signals, taste, feedback, tasteEnabled, libraryFresh, persist)
			if err != nil {
				return instructionDispatchResult[conversationResult]{}, err
			}
			return instructionDispatchResult[conversationResult]{Intent: intent, Value: result}, nil
		case instructionClarify:
			response, status = completedDiscussion(conversationClarification(req)), http.StatusOK
		case instructionWatchlistProposal, instructionEpisodeWatchedProposal:
			result, err := runInstructionActionProposal(ctx, intent, func(ctx context.Context) conversationResult {
				response, status, code := h.runConversationLegacy(ctx, userID, accessToken, req, library, signals, taste, feedback, tasteEnabled, libraryFresh, allowActionFallback)
				return conversationResult{Response: response, Status: status, Code: code}
			})
			if err != nil {
				return instructionDispatchResult[conversationResult]{}, err
			}
			return instructionDispatchResult[conversationResult]{Intent: intent, Value: result}, nil
		default:
			response, status, code = h.runConversationLegacy(ctx, userID, accessToken, req, library, signals, taste, feedback, tasteEnabled, libraryFresh, allowActionFallback)
		}
		return instructionDispatchResult[conversationResult]{Intent: intent, Value: conversationResult{Response: response, Status: status, Code: code}}, nil
	})
	if errors.Is(err, errInstructionDisabled) {
		return conversationResult{Response: conversation.Response{State: conversationStateForCapability(h.AIWorkflowsCapability()), Recommendations: []conversation.Recommendation{}}, Status: http.StatusServiceUnavailable}, nil
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return conversationResult{Response: conversation.Response{State: "canceled", Recommendations: []conversation.Recommendation{}}, Status: http.StatusServiceUnavailable}, nil
		}
		return conversationResult{Response: conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, Status: http.StatusServiceUnavailable, Code: "conversation_unavailable"}, nil
	}
	return result, nil
}

func conversationStateForCapability(capability AIWorkflowsCapability) string {
	if capability == AIWorkflowsMisconfigured {
		return "misconfigured"
	}
	return "disabled"
}

type conversationResult struct {
	Response conversation.Response
	Status   int
	Code     string
}

func (h *Handler) runOrdinaryConversationFlow(ctx context.Context, userID int64, accessToken string, req conversationTurnRequest, library []libraryItem, signals map[string]int, taste []tasteSignal, feedback []directFeedbackSignal, tasteEnabled, libraryFresh bool, persist conversationPersistHook) (conversationResult, error) {
	return runOrdinaryConversationFlow(ctx, ordinaryConversationFlowHooks{
		validateTurn: func(ctx context.Context) (func(), conversationResult, error) {
			if h.conversation == nil || !h.conversationEnabled {
				return nil, conversationResult{Response: conversation.Response{State: "disabled", Recommendations: []conversation.Recommendation{}}, Status: http.StatusServiceUnavailable}, nil
			}
			release, err := h.conversation.BeginTurn(userID)
			switch {
			case errors.Is(err, model.ErrDisabled):
				return nil, conversationResult{Response: conversation.Response{State: "disabled", Recommendations: []conversation.Recommendation{}}, Status: http.StatusServiceUnavailable}, nil
			case errors.Is(err, conversation.ErrBusy):
				return nil, conversationResult{Status: http.StatusConflict, Code: "conversation_busy"}, nil
			case errors.Is(err, conversation.ErrRateLimited):
				return nil, conversationResult{Status: http.StatusTooManyRequests, Code: "conversation_rate_limited"}, nil
			case err != nil:
				return nil, conversationResult{Response: conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, Status: http.StatusServiceUnavailable, Code: "conversation_unavailable"}, nil
			default:
				return release, conversationResult{}, nil
			}
		},
		assemble: func(_ context.Context) (conversation.Request, map[string]int, error) {
			request := req.Request
			request.Context = append([]model.Message(nil), req.Context...)
			if !request.ContextConsent {
				request.Context = nil
			}
			allowedSignals := map[string]int{}
			if request.LibraryConsent {
				for key, value := range signals {
					allowedSignals[key] = value
				}
			}
			return request, allowedSignals, nil
		},
		retrieve: func(ctx context.Context, request conversation.Request, allowedSignals map[string]int) ([]conversation.Candidate, conversationResult, error) {
			return h.retrieveOrdinaryConversationCandidates(ctx, accessToken, req, request, library, allowedSignals, taste, feedback, tasteEnabled, libraryFresh)
		},
		prepare:      h.conversation.PrepareOrdinary,
		selectOutput: h.conversation.SelectOrdinary,
		validate:     h.conversation.ValidateOrdinaryOutput,
		persist:      persist,
	})
}

func (h *Handler) retrieveOrdinaryConversationCandidates(ctx context.Context, accessToken string, req conversationTurnRequest, request conversation.Request, library []libraryItem, signals map[string]int, taste []tasteSignal, feedback []directFeedbackSignal, tasteEnabled, libraryFresh bool) ([]conversation.Candidate, conversationResult, error) {
	if err := takeInstructionRead(ctx, instructionReadDiscovery); err != nil {
		if ctx.Err() != nil {
			return nil, conversationResult{}, ctx.Err()
		}
		return nil, conversationResult{Response: conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, Status: http.StatusServiceUnavailable}, nil
	}
	discovery, discoveryErr := h.discoverySnapshot(ctx)
	query := strings.TrimSpace(req.TitleQuery)
	mediaType := req.TitleType
	intent := parseConversationActionIntent(req.Text)
	if query == "" && intent.title != "" {
		query, mediaType = intent.title, intent.mediaType
	}
	if query != "" && mediaType == "" {
		mediaType = "all"
	}
	candidates := make([]conversation.Candidate, 0, maxConversationCandidates)
	seen := make(map[string]struct{}, maxConversationCandidates)
	excludeQueriedWatched := request.LibraryConsent && requestsNewTitle(req.Text)
	appendCandidate := func(candidate conversation.Candidate, excludeWatched bool) {
		key := candidate.Type + ":" + candidate.ID
		if _, exists := seen[key]; exists || len(candidates) >= maxConversationCandidates {
			return
		}
		watched := request.LibraryConsent && libraryContainsWatched(library, candidate.Type, candidate.ID)
		if excludeWatched && watched {
			return
		}
		candidate.DiscussionOnly = watched
		seen[key] = struct{}{}
		candidates = append(candidates, candidate)
	}
	searchAvailable := false
	if query != "" {
		if err := takeInstructionRead(ctx, instructionReadTitleSearch); err != nil {
			if ctx.Err() != nil {
				return nil, conversationResult{}, ctx.Err()
			}
			return nil, conversationResult{Response: conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, Status: http.StatusServiceUnavailable}, nil
		}
		cacheKey := "conversation:" + mediaType + ":" + strings.ToLower(query)
		results, _, cached := h.catalogCacheGet(cacheKey)
		if !cached {
			var err error
			results, _, err = h.provider.searchTitles(ctx, accessToken, mediaType, query, 1, 5)
			if err != nil {
				if ctx.Err() != nil {
					return nil, conversationResult{}, ctx.Err()
				}
				status := http.StatusServiceUnavailable
				var providerErr providerHTTPError
				if errors.As(err, &providerErr) && providerErr.status == http.StatusTooManyRequests {
					status = http.StatusTooManyRequests
				}
				return nil, conversationResult{Response: conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, Status: status}, nil
			}
			h.catalogCachePut(cacheKey, results, false, 5*time.Minute)
		}
		searchAvailable = true
		for _, item := range results {
			appendCandidate(conversation.Candidate{ID: item.ID, Type: item.Type, Title: item.Title, Year: item.Year, Reason: "A SIMKL search result for your request.", Poster: safeConversationPoster(item.Poster), URL: safeConversationURL(item.URL), Requested: true}, excludeQueriedWatched)
		}
	}
	if discoveryErr != nil && !searchAvailable {
		if ctx.Err() != nil {
			return nil, conversationResult{}, ctx.Err()
		}
		return nil, conversationResult{Response: conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, Status: http.StatusServiceUnavailable}, nil
	}
	var discovered []discoveryItem
	for _, section := range discovery.Sections {
		discovered = append(discovered, section.Items...)
	}
	rankingTaste := append([]tasteSignal(nil), taste...)
	if h.config.RecommendationRankerEnabled && tasteEnabled && request.LibraryConsent && libraryFresh && discoveryErr == nil {
		rankingTaste = append(rankingTaste, libraryRatingSignals(library, discovered)...)
	}
	var ranked []recommendationItem
	if !h.config.RecommendationRankerEnabled {
		ranked = rankRecommendations(discoveryPresentation(discovery), nil, nil, false).Items
	} else {
		ranked = rankRecommendationItems(discovery, nil, signals, rankingTaste, feedback)
	}
	for _, item := range ranked {
		appendCandidate(conversation.Candidate{ID: item.ID, Type: item.Type, Title: item.Title, Year: item.Year, Reason: item.Reason, Poster: safeConversationPoster(item.Poster), URL: safeConversationURL(&item.URL)}, request.LibraryConsent)
	}
	if h.config.RecommendationRankerEnabled && discoveryErr == nil {
		candidates = rankConversationCandidates(candidates, signals, rankingTaste, discoveryFacts(discovered), feedback)
	}
	return candidates, conversationResult{}, nil
}

func (h *Handler) runConversationLegacy(ctx context.Context, userID int64, accessToken string, req conversationTurnRequest, library []libraryItem, signals map[string]int, taste []tasteSignal, feedback []directFeedbackSignal, tasteEnabled, libraryFresh, allowActionFallback bool) (conversation.Response, int, string) {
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

	if isConversationCancel(req.Text) && req.NextPick == nil && req.Discussion == nil && strings.TrimSpace(req.TitleQuery) == "" && req.TitleType == "" {
		response, runErr := h.conversation.Run(ctx, userID, req.Request, nil, nil)
		if runErr != nil {
			return conversation.Response{}, http.StatusBadRequest, "invalid_conversation_request"
		}
		return response, http.StatusOK, ""
	}
	if pick, ok := req.nextPickIntent(); ok {
		response := h.runNextPick(ctx, accessToken, req, library, taste, feedback, tasteEnabled, libraryFresh, pick)
		return response, http.StatusOK, ""
	}
	if req.Discussion != nil {
		response, status, code := h.runDiscussion(ctx, accessToken, req, library)
		return response, status, code
	}
	if allowActionFallback && !req.LibraryConsent && (intent.action == "watchlist" || intent.action == "episode_watched") {
		return conversation.Response{
			State:           "completed",
			Reply:           `Turn on “Use my SIMKL library” for this conversation so I can check the exact title and prepare a confirmation.`,
			Recommendations: []conversation.Recommendation{},
		}, http.StatusOK, ""
	}

	if err := takeInstructionRead(ctx, instructionReadDiscovery); err != nil {
		return conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, http.StatusServiceUnavailable, ""
	}
	discovery, discoveryErr := h.discoverySnapshot(ctx)
	rankingTaste := append([]tasteSignal(nil), taste...)
	if h.config.RecommendationRankerEnabled && tasteEnabled && req.LibraryConsent && libraryFresh && discoveryErr == nil {
		var discovered []discoveryItem
		for _, section := range discovery.Sections {
			discovered = append(discovered, section.Items...)
		}
		rankingTaste = append(rankingTaste, libraryRatingSignals(library, discovered)...)
	}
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
		if allowActionFallback && req.LibraryConsent && intent.action == "watchlist" && intent.title != "" && normalizeActionTitle(candidate.Title) == normalizeActionTitle(intent.title) && (intent.mediaType == "" || candidate.Type == intent.mediaType) {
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
	if allowActionFallback && req.LibraryConsent && intent.action == "episode_watched" && intent.title == "" {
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
		if err := takeInstructionRead(ctx, instructionReadTitleSearch); err != nil {
			return conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, http.StatusServiceUnavailable, ""
		}
		key := "conversation:" + mediaType + ":" + strings.ToLower(query)
		results, _, cached := h.catalogCacheGet(key)
		if !cached {
			results, _, err = h.provider.searchTitles(ctx, accessToken, mediaType, query, 1, 5)
			if err != nil {
				if ctx.Err() != nil {
					return canceledConversationResponse()
				}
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
			appendCandidate(conversation.Candidate{ID: item.ID, Type: item.Type, Title: item.Title, Year: item.Year, Reason: "A SIMKL search result for your request.", Poster: poster, URL: page, Requested: true}, excludeQueriedWatched)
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
		if ctx.Err() != nil {
			return canceledConversationResponse()
		}
		return conversation.Response{State: "unavailable", Recommendations: []conversation.Recommendation{}}, http.StatusServiceUnavailable, ""
	}
	var base []recommendationItem
	if !h.config.RecommendationRankerEnabled {
		base = rankRecommendations(discoveryPresentation(discovery), nil, nil, false).Items
	} else {
		base = rankRecommendationItems(discovery, nil, signals, rankingTaste, feedback)
	}
	for _, item := range base {
		poster := safeConversationPoster(item.Poster)
		page := safeConversationURL(&item.URL)
		appendCandidate(conversation.Candidate{ID: item.ID, Type: item.Type, Title: item.Title, Year: item.Year, Reason: item.Reason, Poster: poster, URL: page}, req.LibraryConsent)
	}
	if allowActionFallback && req.LibraryConsent && intent.action == "episode_watched" {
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
		var discovered []discoveryItem
		for _, section := range discovery.Sections {
			discovered = append(discovered, section.Items...)
		}
		candidates = rankConversationCandidates(candidates, signals, rankingTaste, discoveryFacts(discovered), feedback)
	}

	response, err := h.conversation.Run(ctx, userID, req.Request, candidates, signals)
	if err != nil {
		if errors.Is(err, conversation.ErrInvalidInput) {
			return conversation.Response{}, http.StatusBadRequest, "invalid_conversation_request"
		}
		return conversation.Response{}, http.StatusServiceUnavailable, "conversation_unavailable"
	}
	if ctx.Err() != nil {
		return canceledConversationResponse()
	}
	if !allowActionFallback {
		response.Proposal = nil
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

func canceledConversationResponse() (conversation.Response, int, string) {
	return conversation.Response{State: "canceled", Recommendations: []conversation.Recommendation{}}, http.StatusServiceUnavailable, ""
}

func writeConversationCanceledIfDone(w http.ResponseWriter, r *http.Request) bool {
	if r.Context().Err() == nil {
		return false
	}
	writeConversationState(w, http.StatusServiceUnavailable, conversation.Response{State: "canceled", Recommendations: []conversation.Recommendation{}})
	return true
}

func (h *Handler) runNextPick(ctx context.Context, accessToken string, req conversationTurnRequest, library []libraryItem, taste []tasteSignal, feedback []directFeedbackSignal, tasteEnabled, libraryFresh bool, pick *nextPickRequest) conversation.Response {
	ctx = withInstructionReadBudget(ctx)
	uncertain := func() conversation.Response {
		return conversation.Response{State: "completed", Reply: nextPickUncertainReply, Recommendations: []conversation.Recommendation{}}
	}
	if !req.LibraryConsent || !libraryFresh {
		return uncertain()
	}
	if err := takeInstructionRead(ctx, instructionReadDiscovery); err != nil {
		return uncertain()
	}
	discovery, err := h.discoverySnapshot(ctx)
	if err != nil {
		return uncertain()
	}
	var target *discoveryItem
	if req.Discussion != nil {
		if err := takeInstructionRead(ctx, instructionReadTitleSearch); err != nil {
			return uncertain()
		}
		matches, hasMore, err := h.exactDiscussionMatches(ctx, accessToken, req.Discussion)
		if err != nil {
			return uncertain()
		}
		if len(matches) != 1 || hasMore {
			return conversation.Response{State: "completed", Reply: "I couldn’t identify one exact title. Add its release year or clarify which version you mean.", Recommendations: []conversation.Recommendation{}}
		}
		result := matches[0]
		candidate := discoveryItem{ID: result.ID, Type: result.Type, Title: result.Title, Year: result.Year, Poster: result.Poster}
		if result.URL != nil {
			candidate.URL = *result.URL
		}
		target = &candidate
	}
	candidates := make([]discoveryItem, 0)
	for _, section := range discovery.Sections {
		for _, item := range section.Items {
			if pick.MediaType != "" && item.Type != pick.MediaType {
				continue
			}
			candidates = append(candidates, item)
		}
	}
	excluded, _ := recommendationLibrarySignals(library)
	if target != nil {
		excluded[target.Type+":"+target.ID] = struct{}{}
	}
	var tasteSignals []tasteSignal
	if pick.UseTasteProfile && tasteEnabled && libraryFresh {
		for _, signal := range taste {
			if signal.Kind == "genre" && (signal.Polarity == "like" || signal.Polarity == "avoid") && (signal.Source == "user_explicit" || signal.Source == "user_correction" || signal.Source == "confirmed_inference") {
				tasteSignals = append(tasteSignals, signal)
			}
		}
	}
	if pick.Genre == "" && len(tasteSignals) == 0 {
		return uncertain()
	}
	constraints := rankingConstraints{MediaType: pick.MediaType, RequiredGenre: pick.Genre}
	filteredFeedback := make([]directFeedbackSignal, 0, len(feedback))
	for _, signal := range feedback {
		if signal.Action == "not_for_me" {
			filteredFeedback = append(filteredFeedback, signal)
		}
	}
	facts := discoveryFacts(candidates)
	ranked := rankCandidates(rankingRequest{Candidates: candidates, Excluded: excluded, Constraints: constraints, Facts: facts, Taste: tasteSignals, Feedback: filteredFeedback})
	if len(ranked) == 0 {
		return conversation.Response{State: "completed", Reply: nextPickNoFitReply, Recommendations: []conversation.Recommendation{}}
	}
	for _, candidate := range ranked {
		genres := facts[candidate.Item.Type+":"+candidate.Item.ID].Genres
		groundedGenre := pick.Genre != "" && tonightHasCanonicalGenre(&genres, canonicalGenre(pick.Genre))
		groundedTaste := false
		tasteGenre := ""
		for _, evidence := range candidate.Evidence {
			if evidence.Kind != "taste_preference" || evidence.Value != 1 {
				continue
			}
			for _, signal := range tasteSignals {
				if signal.EvidenceID == evidence.ID && signal.Polarity == "like" {
					if genre, ok := tonightGroupGenre(signal.Value); ok {
						groundedTaste = true
						tasteGenre = genre
					}
				}
			}
		}
		if !groundedGenre && !groundedTaste {
			continue
		}
		reason := "Matches a saved " + tasteGenre + " preference."
		if groundedGenre {
			reason = "Matches the " + pick.Genre + " genre you asked for."
		}
		return conversation.Response{State: "completed", Reply: "Here’s one option to consider.", Recommendations: []conversation.Recommendation{{ID: candidate.Item.ID, Type: candidate.Item.Type, Title: candidate.Item.Title, Year: candidate.Item.Year, Poster: safeConversationPoster(candidate.Item.Poster), URL: safeConversationURL(&candidate.Item.URL), Reason: reason}}}
	}
	return uncertain()
}

func rankConversationCandidates(candidates []conversation.Candidate, signals map[string]int, taste []tasteSignal, facts map[string]verifiedCandidateFacts, feedback ...[]directFeedbackSignal) []conversation.Candidate {
	byID := make(map[string]conversation.Candidate, len(candidates))
	items := make([]discoveryItem, 0, len(candidates))
	ordered := make([]conversation.Candidate, 0, len(candidates))
	requested := make(map[string]struct{})
	for _, candidate := range candidates {
		if candidate.Offer != nil {
			ordered = append(ordered, candidate)
			continue
		}
		key := candidate.Type + ":" + candidate.ID
		byID[key] = candidate
		items = append(items, discoveryItem{ID: candidate.ID, Type: candidate.Type, Title: candidate.Title, Year: candidate.Year, Poster: candidate.Poster})
		if candidate.Requested {
			delete(facts, key)
			requested[key] = struct{}{}
		}
	}
	var feedbackSignals []directFeedbackSignal
	if len(feedback) > 0 {
		for _, signal := range feedback[0] {
			if _, isRequested := requested[signal.MediaType+":"+strconv.FormatInt(signal.ItemID, 10)]; !isRequested {
				feedbackSignals = append(feedbackSignals, signal)
			}
		}
	}
	for _, ranked := range rankCandidates(rankingRequest{Candidates: items, TypeCounts: signals, Taste: taste, Facts: facts, Feedback: feedbackSignals}) {
		key := ranked.Item.Type + ":" + ranked.Item.ID
		candidate := byID[key]
		if ranked.Reason != "" {
			candidate.Reason = ranked.Reason
		} else if candidate.Reason == "" {
			candidate.Reason = "A title from the available results."
		}
		candidate.ReasonKey = ranked.ReasonKey
		ordered = append(ordered, candidate)
	}
	return ordered
}

func librarySnapshotFresh(snapshot librarySnapshot, now time.Time) bool {
	return snapshot.LastSuccessAt != nil &&
		(snapshot.LastAttemptAt == nil || !snapshot.LastAttemptAt.After(*snapshot.LastSuccessAt)) &&
		(snapshot.RetryAt == nil || !snapshot.RetryAt.After(now))
}

func libraryRatingSignals(library []libraryItem, candidates []discoveryItem) []tasteSignal {
	facts := discoveryFacts(candidates)
	rated := make([]libraryItem, 0, maxRatedTitlesForTaste)
	seen := make(map[string]struct{})
	for _, item := range library {
		if item.UserRating == nil || *item.UserRating < 1 || *item.UserRating > 10 {
			continue
		}
		if *item.UserRating >= 5 && *item.UserRating <= 7 {
			continue
		}
		if len(facts[item.Type+":"+item.ID].Genres) == 0 {
			continue
		}
		identity := item.Type + ":" + item.ID
		if _, duplicate := seen[identity]; duplicate {
			continue
		}
		seen[identity] = struct{}{}
		rated = append(rated, item)
	}
	sort.Slice(rated, func(i, j int) bool {
		return rated[i].Type+":"+rated[i].ID < rated[j].Type+":"+rated[j].ID
	})
	if len(rated) > maxRatedTitlesForTaste {
		rated = rated[:maxRatedTitlesForTaste]
	}
	type ratingAggregate struct {
		score float64
		count int
		value string
	}
	aggregates := make(map[string]ratingAggregate)
	for _, item := range rated {
		rating := *item.UserRating
		score := 0.0
		if rating >= 8 {
			score = 1
		} else if rating <= 4 {
			score = -1
		}
		if score == 0 {
			continue
		}
		seenGenres := make(map[string]struct{})
		for _, genre := range facts[item.Type+":"+item.ID].Genres {
			canonical := canonicalGenre(genre)
			if canonical == "" {
				continue
			}
			if _, duplicate := seenGenres[canonical]; duplicate {
				continue
			}
			seenGenres[canonical] = struct{}{}
			key := item.Type + ":" + canonical
			aggregate := aggregates[key]
			aggregate.score += score
			aggregate.count++
			aggregate.value = genre
			aggregates[key] = aggregate
		}
	}
	keys := make([]string, 0, len(aggregates))
	for key := range aggregates {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	signals := make([]tasteSignal, 0, len(keys))
	for _, key := range keys {
		aggregate := aggregates[key]
		if aggregate.score == 0 {
			continue
		}
		weight := math.Min(0.35, 0.35*math.Abs(aggregate.score)/float64(aggregate.count))
		polarity := "like"
		if aggregate.score < 0 {
			polarity = "avoid"
		}
		mediaType := strings.SplitN(key, ":", 2)[0]
		signals = append(signals, tasteSignal{Kind: "genre", Value: aggregate.value, Weight: weight, Scope: mediaType, Polarity: polarity, Source: "simkl_rating"})
	}
	return signals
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
