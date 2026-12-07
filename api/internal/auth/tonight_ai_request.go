package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/conversation"
	"github.com/vasujain275/milo/internal/conversation/model"
)

var (
	errTasteMemoryDisabled      = errors.New("taste memory is disabled")
	errTonightRefinementMissing = errors.New("Tonight refinement is missing")
	errTonightRefinementInvalid = errors.New("Tonight refinement is invalid")
	errTonightRuntimeUnknown    = errors.New("Tonight refinement runtime is unknown")
	errTonightEvidenceChanged   = errors.New("Tonight evidence changed during retrieval")
)

func (h *Handler) runConversationTonightAI(ctx context.Context, chat conversationTurnRequest, pick *nextPickRequest) conversation.Response {
	started := time.Now()
	telemetryStatus := "provider_unavailable"
	enteredExecute := false
	defer func() {
		if enteredExecute {
			return
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			telemetryStatus = "canceled"
		} else if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			telemetryStatus = "timeout"
		}
		h.recommendationTelemetry.recordTonightAIRequest(telemetryStatus, time.Since(started), 0, false, 0, 0, false, false)
	}()
	response := conversation.Response{State: "completed", Recommendations: []conversation.Recommendation{}}
	fail := func(status string) conversation.Response {
		telemetryStatus = status
		return conversationResponseFromTonightAI(response, tonightAIErrorResponse(status), uuid.Nil)
	}
	if pick == nil {
		return fail("provider_unavailable")
	}
	if capability := h.TonightAICapability(); capability != TonightAIAvailable {
		return fail(string(capability))
	}
	if chat.UseLibraryEvidence && !chat.LibraryConsent {
		return fail("consent_required")
	}
	if chat.httpRequest == nil {
		return fail("provider_unavailable")
	}
	req := tonightRequest{Mode: "ai", MediaTypes: append([]string{}, tonightMediaTypes...), UseTasteProfile: pick.UseTasteProfile, UseLibraryEvidence: chat.UseLibraryEvidence}
	if pick.MediaType != "" {
		req.MediaTypes = []string{pick.MediaType}
	}
	if pick.Genre != "" {
		genre := pick.Genre
		req.Constraints.GroupPrompt = &genre
	}
	if err := validateTonightRequest(req); err != nil {
		return fail("no_fit")
	}
	if err := chat.httpRequest.Context().Err(); err != nil {
		if errors.Is(err, context.Canceled) {
			return fail("canceled")
		}
		return fail("timeout")
	}
	requestCtx, cancel := context.WithTimeout(ctx, tonightAIRequestTimeout)
	defer cancel()
	r := chat.httpRequest.WithContext(requestCtx)
	input, userID, role, err := h.loadTonightAIInput(r, req)
	if err != nil {
		return fail(h.tonightConversationFailureStatus(err, requestCtx))
	}
	requestID, err := conversationTonightRequestID(chat, userID)
	if err != nil {
		return fail("provider_unavailable")
	}
	req.RequestID = requestID.String()
	requestFP, err := tonightFingerprint(h.config.TokenEncryptKey, "request", req)
	if err != nil {
		return fail("provider_unavailable")
	}
	evidenceFP, err := tonightFingerprint(h.config.TokenEncryptKey, "ai-evidence", tonightAIEvidence(input))
	if err != nil {
		return fail("provider_unavailable")
	}
	enteredExecute = true
	result, _, _ := h.executeTonightAIRequest(requestCtx, r, req, input, userID, role, requestID, requestFP, evidenceFP, started)
	return conversationResponseFromTonightAI(response, result, requestID)
}

// executeTonightAIRequest is shared by the direct Tonight endpoint and saved or
// stateless chat. It owns receipt reservation, the bounded graph call, and the
// durable terminal result so both entry points have identical replay semantics.
func (h *Handler) executeTonightAIRequest(ctx context.Context, r *http.Request, req tonightRequest, input tonightAIInput, userID int64, role string, requestID uuid.UUID, requestFP, evidenceFP []byte, started time.Time) (response tonightResponse, httpStatus int, terminal bool) {
	selectorCalls := 0
	usageKnown := false
	inputTokens, outputTokens := 0, 0
	impressionCommitted, replay := false, false
	defer func() {
		status := response.Status
		if errors.Is(ctx.Err(), context.Canceled) {
			status = "canceled"
		} else if errors.Is(ctx.Err(), context.DeadlineExceeded) && (status == "" || status == "provider_unavailable" || status == "in_progress") {
			status = "timeout"
		}
		if status == "" {
			status = "provider_unavailable"
		}
		h.recommendationTelemetry.recordTonightAIRequest(status, time.Since(started), selectorCalls, usageKnown, inputTokens, outputTokens, impressionCommitted, replay)
	}()
	runToken := uuid.New()
	terminal, response, status := h.reserveTonightAI(ctx, userID, requestID, requestFP, evidenceFP, runToken, input)
	if status != 0 || terminal {
		replay = terminal && response.Status != "in_progress"
		return response, status, terminal
	}
	var persistedTerminal *tonightResponse
	response, err := runTonightAI(ctx, tonightAIHooks{
		GateAndValidate: func(context.Context) (tonightResponse, bool, error) {
			if capability := h.TonightAICapability(); capability != TonightAIAvailable {
				return tonightAIErrorResponse(string(capability)), true, nil
			}
			return tonightResponse{}, false, nil
		},
		RetrieveAndFilter: func(retrieveCtx context.Context) (tonightAIInput, error) {
			fresh, freshUserID, freshRole, retrieveErr := h.loadTonightAIInput(r.WithContext(retrieveCtx), req)
			if retrieveErr != nil {
				return tonightAIInput{}, retrieveErr
			}
			freshFP, fingerprintErr := tonightFingerprint(h.config.TokenEncryptKey, "ai-evidence", tonightAIEvidence(fresh))
			if fingerprintErr != nil {
				return tonightAIInput{}, fingerprintErr
			}
			if freshUserID != userID || freshRole != role || !hmac.Equal(freshFP, evidenceFP) {
				stale := tonightAIErrorResponse("stale_evidence")
				if finishErr := h.finishTonightAI(retrieveCtx, userID, requestID, runToken, "terminal", stale); finishErr != nil {
					return tonightAIInput{}, finishErr
				}
				persistedTerminal = &stale
				return tonightAIInput{}, errTonightEvidenceChanged
			}
			input = fresh
			return fresh, nil
		},
		Select: func(callCtx context.Context, messages []model.Message) (string, error) {
			selectorCalls++
			content, usage, selectErr := h.conversation.SelectTonightWithUsage(callCtx, messages)
			if usage != nil {
				usageKnown = true
				inputTokens, outputTokens = usage.InputTokens, usage.OutputTokens
			}
			return content, selectErr
		},
		PersistImpression: func(callCtx context.Context, selected tonightResponse) (tonightResponse, error) {
			persisted, persistErr := h.persistTonightAI(callCtx, r, req, input, userID, role, requestID, requestFP, evidenceFP, runToken, selected)
			if persistErr == nil && persisted.Status == "success" {
				impressionCommitted = true
			}
			if persistErr != nil && (persisted.Status == "stale_evidence" || persisted.Status == "disabled" || persisted.Status == "misconfigured") {
				persistedTerminal = &persisted
			}
			return persisted, persistErr
		},
	})
	if err != nil {
		if persistedTerminal != nil {
			return *persistedTerminal, 0, true
		}
		if errors.Is(err, errTonightEvidenceChanged) {
			return tonightAIErrorResponse("stale_evidence"), 0, true
		}
		if errors.Is(err, context.Canceled) {
			// The selector may already have received this request, so leave the
			// lease pending and let an identical retry observe it.
			return tonightAIErrorResponse("in_progress"), http.StatusRequestTimeout, true
		}
		statusName := "provider_unavailable"
		if errors.Is(err, context.DeadlineExceeded) {
			statusName = "timeout"
		}
		response = tonightAIErrorResponse(statusName)
		persistCtx := ctx
		if statusName == "timeout" {
			var persistCancel context.CancelFunc
			persistCtx, persistCancel = context.WithTimeout(context.WithoutCancel(ctx), time.Second)
			defer persistCancel()
		}
		if persistErr := h.finishTonightAI(persistCtx, userID, requestID, runToken, "terminal", response); persistErr != nil {
			return tonightAIErrorResponse("in_progress"), http.StatusServiceUnavailable, true
		}
		return response, 0, true
	}
	if persistedTerminal != nil {
		return *persistedTerminal, 0, true
	}
	if response.Status == "" || response.Status == "unavailable" {
		response = tonightAIErrorResponse("provider_unavailable")
	}
	if response.Status != "success" {
		if err := h.finishTonightAI(ctx, userID, requestID, runToken, "terminal", response); err != nil {
			return tonightAIErrorResponse("in_progress"), http.StatusServiceUnavailable, true
		}
	}
	return response, 0, false
}

func conversationTonightRequestID(chat conversationTurnRequest, userID int64) (uuid.UUID, error) {
	if chat.threadID != uuid.Nil {
		turnID, err := uuid.Parse(chat.TurnID)
		if err != nil || turnID == uuid.Nil {
			return uuid.Nil, errors.New("missing saved turn identity")
		}
		seed := []byte("milo-chat-tonight-v1:" + strconv.FormatInt(userID, 10) + ":" + chat.threadID.String() + ":" + turnID.String())
		digest := sha256.Sum256(seed)
		var id uuid.UUID
		copy(id[:], digest[:16])
		id[6] = (id[6] & 0x0f) | 0x50
		id[8] = (id[8] & 0x3f) | 0x80
		return id, nil
	}
	if chat.NextPickRequestID == "" {
		return uuid.Nil, errors.New("stateless AI next-pick requires request id")
	}
	return uuid.Parse(chat.NextPickRequestID)
}

// conversationTonightReplay validates a saved chat card against the current
// capability and evidence. It never calls the model; revoked or changed inputs
// make the cached card unavailable instead of replaying stale personal output.
func (h *Handler) conversationTonightReplay(ctx context.Context, r *http.Request, chat conversationTurnRequest, userID int64, role string) (tonightResponse, string) {
	started := time.Now()
	status := "stale_evidence"
	defer func() {
		h.recommendationTelemetry.recordTonightAIRequest(status, time.Since(started), 0, false, 0, 0, false, true)
	}()
	pick, ok := chat.nextPickIntent()
	if !ok || chat.NextPickMode != "ai" || (chat.UseLibraryEvidence && !chat.LibraryConsent) {
		return tonightResponse{}, "stale_evidence"
	}
	if capability := h.TonightAICapability(); capability != TonightAIAvailable {
		return tonightResponse{}, string(capability)
	}
	requestID, err := conversationTonightRequestID(chat, userID)
	if err != nil {
		return tonightResponse{}, "stale_evidence"
	}
	req := tonightRequest{Mode: "ai", RequestID: requestID.String(), MediaTypes: append([]string{}, tonightMediaTypes...), UseTasteProfile: pick.UseTasteProfile, UseLibraryEvidence: chat.UseLibraryEvidence}
	if pick.MediaType != "" {
		req.MediaTypes = []string{pick.MediaType}
	}
	if pick.Genre != "" {
		genre := pick.Genre
		req.Constraints.GroupPrompt = &genre
	}
	cacheOnlyRequest := r.WithContext(withDiscoveryCacheOnly(ctx))
	input, currentUserID, currentRole, err := h.loadTonightAIInput(cacheOnlyRequest, req)
	if err != nil || currentUserID != userID || currentRole != role {
		return tonightResponse{}, h.tonightConversationFailureStatus(err, ctx)
	}
	if input.Discovery.Stale {
		return tonightResponse{}, "stale_evidence"
	}
	requestFP, err := tonightFingerprint(h.config.TokenEncryptKey, "request", req)
	if err != nil {
		return tonightResponse{}, "provider_unavailable"
	}
	evidenceFP, err := tonightFingerprint(h.config.TokenEncryptKey, "ai-evidence", tonightAIEvidence(input))
	if err != nil {
		return tonightResponse{}, "provider_unavailable"
	}
	tx, authUserID, authRole, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		return tonightResponse{}, h.tonightConversationFailureStatus(err, ctx)
	}
	defer func() { _ = tx.Rollback() }()
	if authUserID != userID || authRole != role {
		return tonightResponse{}, "stale_evidence"
	}
	receipt, err := readTonightAIReceipt(ctx, tx, userID, requestID, false)
	if err != nil {
		return tonightResponse{}, "stale_evidence"
	}
	if !hmac.Equal(receipt.RequestFingerprint, requestFP) || !hmac.Equal(receipt.EvidenceFingerprint, evidenceFP) {
		return tonightResponse{}, "stale_evidence"
	}
	if receipt.State != "terminal" && receipt.State != "completed" {
		return tonightResponse{}, "in_progress"
	}
	var response tonightResponse
	if err := json.Unmarshal(receipt.Response, &response); err != nil {
		return tonightResponse{}, "stale_evidence"
	}
	status = response.Status
	return response, response.Status
}

func conversationResponseFromTonightAI(response conversation.Response, result tonightResponse, requestID uuid.UUID) conversation.Response {
	response.NextPickStatus = result.Status
	if requestID != uuid.Nil {
		response.NextPickRequestID = requestID.String()
	}
	if result.Status != "success" {
		response.NextPickSource = ""
		response.Reply = "I couldn’t make an AI pick right now."
		switch result.Status {
		case "no_fit":
			response.Reply = nextPickNoFitReply
		case "disabled":
			response.Reply = "AI Tonight is disabled for this instance."
		case "misconfigured":
			response.Reply = "AI Tonight is not configured correctly."
		case "provider_unavailable", "timeout":
			response.Reply = "AI Tonight is temporarily unavailable. Please try again."
		case "consent_required":
			response.Reply = "Turn on library access for this conversation so I can make a grounded pick."
		case "taste_memory_disabled":
			response.Reply = "Turn on Taste Memory or ask for a pick without saved preferences."
		}
		return response
	}
	response.NextPickSource = "ai"
	if len(result.Items) != 1 {
		response.NextPickSource = ""
		response.NextPickStatus = "provider_unavailable"
		response.Reply = "I couldn’t make an AI pick right now."
		return response
	}
	item := result.Items[0]
	response.Reply = "Here’s one option to consider."
	response.Recommendations = []conversation.Recommendation{{ID: item.ID, Type: item.Type, Title: item.Title, Year: item.Year, Poster: item.Poster, URL: conversationURLPointer(item.URL), Reason: item.Reason, ReasonKey: item.ReasonKey, CandidateImpressionID: item.CandidateImpressionID, Uncertainty: item.Uncertainty}}
	return response
}

func conversationURLPointer(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func (h *Handler) tonightConversationFailureStatus(err error, ctx context.Context) string {
	if errors.Is(err, errTasteMemoryDisabled) {
		return "taste_memory_disabled"
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return "canceled"
	}
	if capability := h.TonightAICapability(); capability != TonightAIAvailable {
		return string(capability)
	}
	return "provider_unavailable"
}

type tonightAIReceipt struct {
	RequestFingerprint  []byte
	EvidenceFingerprint []byte
	RunToken            uuid.UUID
	State               string
	Status              string
	Response            []byte
	ReservationExpires  time.Time
}

func (h *Handler) tonightAI(w http.ResponseWriter, r *http.Request, req tonightRequest) {
	started := time.Now()
	telemetryStatus := "provider_unavailable"
	enteredExecute := false
	defer func() {
		if enteredExecute {
			return
		}
		if errors.Is(r.Context().Err(), context.Canceled) {
			telemetryStatus = "canceled"
		} else if errors.Is(r.Context().Err(), context.DeadlineExceeded) {
			telemetryStatus = "timeout"
		}
		h.recommendationTelemetry.recordTonightAIRequest(telemetryStatus, time.Since(started), 0, false, 0, 0, false, false)
	}()
	requestCtx := r.Context()
	ctx, cancel := context.WithTimeout(requestCtx, tonightAIRequestTimeout)
	defer cancel()
	r = r.WithContext(ctx)
	gateTx, gateUserID, _, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		telemetryStatus = h.tonightConversationFailureStatus(err, ctx)
		h.writeLibraryAuthError(w, err)
		return
	}
	if err := gateTx.Commit(); err != nil {
		telemetryStatus = "provider_unavailable"
		writeTonightAI(w, http.StatusServiceUnavailable, tonightAIErrorResponse("provider_unavailable"))
		return
	}
	if capability := h.TonightAICapability(); capability != TonightAIAvailable {
		telemetryStatus = string(capability)
		writeTonightAI(w, http.StatusServiceUnavailable, tonightAIErrorResponse(string(capability)))
		return
	}
	requestID, _ := uuid.Parse(req.RequestID)
	req.RequestID = requestID.String()
	fingerprint, err := tonightFingerprint(h.config.TokenEncryptKey, "request", req)
	if err != nil {
		telemetryStatus = "provider_unavailable"
		writeTonightAI(w, http.StatusServiceUnavailable, tonightAIErrorResponse("provider_unavailable"))
		return
	}

	// Authenticate and read only owner-scoped data. A shared request excludes
	// private taste and feedback from retrieval even when its personal toggles
	// are present in the request.
	input, userID, role, err := h.loadTonightAIInput(r, req)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			telemetryStatus = "timeout"
			writeTonightAI(w, http.StatusGatewayTimeout, tonightAIErrorResponse("timeout"))
			return
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			telemetryStatus = "canceled"
			return
		}
		if errors.Is(err, errTasteMemoryDisabled) {
			telemetryStatus = "taste_memory_disabled"
			writeError(w, http.StatusForbidden, "taste_memory_disabled")
			return
		}
		if errors.Is(err, errTonightRefinementMissing) {
			telemetryStatus = "refinement_not_found"
			writeError(w, http.StatusNotFound, "refinement_not_found")
			return
		}
		if errors.Is(err, errTonightRefinementInvalid) {
			telemetryStatus = "refinement_constraints_invalid"
			writeError(w, http.StatusUnprocessableEntity, "refinement_constraints_invalid")
			return
		}
		if errors.Is(err, errTonightRuntimeUnknown) {
			telemetryStatus = "refinement_runtime_unknown"
			writeError(w, http.StatusUnprocessableEntity, "refinement_runtime_unknown")
			return
		}
		if errors.Is(err, errSessionInvalid) {
			h.writeLibraryAuthError(w, err)
			return
		}
		writeTonightAI(w, http.StatusServiceUnavailable, tonightAIErrorResponse("provider_unavailable"))
		return
	}
	if userID != gateUserID {
		telemetryStatus = "provider_unavailable"
		h.writeLibraryAuthError(w, errSessionInvalid)
		return
	}
	if capability := h.TonightAICapability(); capability != TonightAIAvailable {
		telemetryStatus = string(capability)
		status := string(capability)
		writeTonightAI(w, http.StatusServiceUnavailable, tonightAIErrorResponse(status))
		return
	}
	evidenceFingerprint, err := tonightFingerprint(h.config.TokenEncryptKey, "ai-evidence", tonightAIEvidence(input))
	if err != nil {
		telemetryStatus = "provider_unavailable"
		writeTonightAI(w, http.StatusServiceUnavailable, tonightAIErrorResponse("provider_unavailable"))
		return
	}
	enteredExecute = true
	response, runStatus, _ := h.executeTonightAIRequest(r.Context(), r, req, input, userID, role, requestID, fingerprint, evidenceFingerprint, started)
	if runStatus != 0 {
		writeTonightAI(w, runStatus, response)
		return
	}
	writeTonightAI(w, tonightAIHTTPStatus(response.Status), response)
}

func (h *Handler) loadTonightAIInput(r *http.Request, req tonightRequest) (tonightAIInput, int64, string, error) {
	tx, userID, role, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		return tonightAIInput{}, 0, "", err
	}
	defer func() { _ = tx.Rollback() }()
	kind, err := tonightRefinementKind(req)
	if err != nil {
		return tonightAIInput{}, 0, "", errTonightRefinementInvalid
	}
	var refinement *tonightRefinementSource
	if req.RefineFrom != nil {
		refinement, err = loadTonightRefinementSource(r.Context(), tx, userID, req.RefineFrom)
		if errors.Is(err, sql.ErrNoRows) {
			return tonightAIInput{}, 0, "", errTonightRefinementMissing
		}
		if err != nil {
			return tonightAIInput{}, 0, "", err
		}
		if err := inheritTonightControls(&req, refinement.Controls); err != nil || validateEffectiveTonightControls(req) != nil {
			return tonightAIInput{}, 0, "", errTonightRefinementInvalid
		}
	}
	library, err := readLibrarySnapshot(r.Context(), tx, userID)
	if err != nil {
		return tonightAIInput{}, 0, "", err
	}
	together := req.Constraints.Together != nil && *req.Constraints.Together
	var taste []tasteSignal
	if req.UseTasteProfile && !together {
		var enabled bool
		taste, enabled, err = loadTasteSignals(r, tx, userID, role)
		if err != nil {
			return tonightAIInput{}, 0, "", err
		}
		if !enabled {
			return tonightAIInput{}, 0, "", errTasteMemoryDisabled
		}
	}
	var feedback []directFeedbackSignal
	if !together {
		feedback, err = loadDirectFeedbackSignals(r.Context(), tx, userID, h.now())
		if err != nil {
			return tonightAIInput{}, 0, "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return tonightAIInput{}, 0, "", err
	}
	discovery, err := h.discoverySnapshot(r.Context())
	if err != nil {
		return tonightAIInput{}, 0, "", err
	}
	if kind == "shorter" {
		target := findTonightDiscoveryItem(discovery, refinement.MediaType, strconv.FormatInt(refinement.ItemID, 10))
		if target == nil || target.runtimeMinutes == nil || *target.runtimeMinutes < 2 {
			return tonightAIInput{}, 0, "", errTonightRuntimeUnknown
		}
		limit := *target.runtimeMinutes - 1
		if req.Constraints.AvailableMinutes == nil || limit < *req.Constraints.AvailableMinutes {
			req.Constraints.AvailableMinutes = &limit
		}
	}
	now := h.now().UTC()
	updatedAt := library.LastSuccessAt
	stale := updatedAt == nil || (library.LastAttemptAt != nil && library.LastAttemptAt.After(*updatedAt)) || (library.RetryAt != nil && library.RetryAt.After(now))
	var target *discoveryItem
	if refinement != nil {
		target = findTonightDiscoveryItem(discovery, refinement.MediaType, strconv.FormatInt(refinement.ItemID, 10))
	}
	return tonightAIInput{Request: req, Discovery: discovery, Library: library.Items, LibraryUpdatedAt: updatedAt, LibraryStale: stale, Taste: taste, Feedback: feedback, Refinement: refinement, RefinementKind: kind, RefinementTarget: target}, userID, role, nil
}

func tonightAIEvidence(input tonightAIInput) any {
	type libraryEvidence struct {
		ID     string `json:"id"`
		Type   string `json:"type"`
		Status string `json:"status"`
		Title  string `json:"title,omitempty"`
		Rating *int   `json:"rating,omitempty"`
	}
	type candidateEvidence struct {
		ID      string   `json:"id"`
		Type    string   `json:"type"`
		Title   string   `json:"title"`
		Genres  []string `json:"genres,omitempty"`
		Runtime *int     `json:"runtime,omitempty"`
	}
	type refinementEvidence struct {
		ImpressionID string          `json:"impression_id"`
		CandidateID  string          `json:"candidate_id"`
		Type         string          `json:"type"`
		ID           int64           `json:"id"`
		Controls     tonightControls `json:"controls"`
	}
	type evidence struct {
		Request        tonightRequest         `json:"request"`
		Library        []libraryEvidence      `json:"library"`
		LibraryAt      *time.Time             `json:"library_at,omitempty"`
		LibraryStale   bool                   `json:"library_stale"`
		Discovery      []candidateEvidence    `json:"discovery"`
		DiscoveryAt    time.Time              `json:"discovery_at"`
		DiscoveryStale bool                   `json:"discovery_stale"`
		Taste          []tonightAIFact        `json:"taste,omitempty"`
		Feedback       []directFeedbackSignal `json:"feedback,omitempty"`
		Refinement     *refinementEvidence    `json:"refinement,omitempty"`
	}
	// RequestID scopes the durable receipt, but is not user evidence. Chat learns
	// its owner-scoped ID after loading evidence, so exclude it from the evidence
	// fingerprint used to compare the preflight and fresh retrieval snapshots.
	evidenceRequest := input.Request
	evidenceRequest.RequestID = ""
	result := evidence{Request: evidenceRequest, LibraryAt: input.LibraryUpdatedAt, LibraryStale: input.LibraryStale, DiscoveryAt: input.Discovery.UpdatedAt, DiscoveryStale: input.Discovery.Stale}
	result.Library = make([]libraryEvidence, 0, min(maxLibraryItemsPerRequest, len(input.Library)))
	for i, item := range input.Library {
		if i == maxLibraryItemsPerRequest {
			break
		}
		fact := libraryEvidence{ID: item.ID, Type: item.Type, Status: item.Status}
		if input.Request.UseLibraryEvidence && !input.LibraryStale && (input.Request.Constraints.Together == nil || !*input.Request.Constraints.Together) && item.Status == "plantowatch" {
			fact.Title = item.Title
		}
		result.Library = append(result.Library, fact)
	}
	result.Discovery = make([]candidateEvidence, 0, discoveryCandidateLimit)
	seen := make(map[string]struct{}, discoveryCandidateLimit)
	for _, section := range input.Discovery.Sections {
		for _, item := range section.Items {
			key := item.Type + ":" + item.ID
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			fact := candidateEvidence{ID: item.ID, Type: item.Type, Title: item.Title, Runtime: item.runtimeMinutes}
			if item.genres != nil {
				fact.Genres = append([]string(nil), (*item.genres)...)
			}
			result.Discovery = append(result.Discovery, fact)
			if len(result.Discovery) == discoveryCandidateLimit {
				break
			}
		}
		if len(result.Discovery) == discoveryCandidateLimit {
			break
		}
	}
	together := input.Request.Constraints.Together != nil && *input.Request.Constraints.Together
	result.Taste = tonightAITasteFacts(allowedTonightAITaste(input.Request, input.LibraryStale, together, input.Taste))
	if !together {
		keys := make(map[string]struct{}, len(result.Discovery)+len(input.Library))
		for _, candidate := range result.Discovery {
			keys[candidate.Type+":"+candidate.ID] = struct{}{}
		}
		if input.Request.UseLibraryEvidence && !input.LibraryStale {
			for _, item := range input.Library {
				if item.Status == "plantowatch" {
					keys[item.Type+":"+item.ID] = struct{}{}
				}
			}
		}
		for _, signal := range input.Feedback {
			if _, ok := keys[signal.MediaType+":"+strconv.FormatInt(signal.ItemID, 10)]; ok {
				result.Feedback = append(result.Feedback, signal)
			}
		}
	}
	if input.Refinement != nil {
		result.Refinement = &refinementEvidence{ImpressionID: input.Refinement.ImpressionID.String(), CandidateID: input.Refinement.CandidateID.String(), Type: input.Refinement.MediaType, ID: input.Refinement.ItemID, Controls: input.Refinement.Controls}
	}
	return result
}

func (h *Handler) reserveTonightAI(ctx context.Context, userID int64, requestID uuid.UUID, requestFP, evidenceFP []byte, runToken uuid.UUID, input tonightAIInput) (bool, tonightResponse, int) {
	tx, err := h.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, tonightAIErrorResponse("provider_unavailable"), http.StatusServiceUnavailable
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM public.simkl_tonight_ai_requests WHERE simkl_user_id=$1 AND expires_at<=now()`, userID); err != nil {
		return false, tonightAIErrorResponse("provider_unavailable"), http.StatusServiceUnavailable
	}
	inserted, err := tx.ExecContext(ctx, `INSERT INTO public.simkl_tonight_ai_requests (simkl_user_id,request_id,request_fingerprint,evidence_fingerprint,run_token,state,status) VALUES ($1,$2,$3,$4,$5,'pending','in_progress') ON CONFLICT (simkl_user_id,request_id) DO NOTHING`, userID, requestID, requestFP, evidenceFP, runToken)
	if err != nil {
		return false, tonightAIErrorResponse("provider_unavailable"), http.StatusServiceUnavailable
	}
	started, err := inserted.RowsAffected()
	if err != nil {
		return false, tonightAIErrorResponse("provider_unavailable"), http.StatusServiceUnavailable
	}
	receipt, err := readTonightAIReceipt(ctx, tx, userID, requestID, true)
	if err != nil {
		return false, tonightAIErrorResponse("provider_unavailable"), http.StatusServiceUnavailable
	}
	if !hmac.Equal(receipt.RequestFingerprint, requestFP) {
		return false, tonightAIErrorResponse("conflict"), http.StatusConflict
	}
	if !hmac.Equal(receipt.EvidenceFingerprint, evidenceFP) {
		return false, tonightAIErrorResponse("stale_evidence"), http.StatusConflict
	}
	if started == 1 {
		var deterministicExists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM public.simkl_tonight_impressions WHERE simkl_user_id=$1 AND source='tonight' AND request_id=$2 AND expires_at>now())`, userID, requestID).Scan(&deterministicExists); err != nil {
			return false, tonightAIErrorResponse("provider_unavailable"), http.StatusServiceUnavailable
		}
		if deterministicExists {
			return false, tonightAIErrorResponse("conflict"), http.StatusConflict
		}
		if !h.admitTonightAI(userID) {
			return false, tonightAIErrorResponse("in_progress"), http.StatusTooManyRequests
		}
	}
	if receipt.RunToken != runToken {
		if receipt.State == "pending" {
			if h.now().Before(receipt.ReservationExpires) {
				return false, tonightAIErrorResponse("in_progress"), http.StatusConflict
			}
			response := tonightAIErrorResponse("indeterminate")
			if err := finishTonightAIWithTx(ctx, tx, userID, requestID, receipt.RunToken, "indeterminate", response); err != nil {
				return false, tonightAIErrorResponse("provider_unavailable"), http.StatusServiceUnavailable
			}
			if err := tx.Commit(); err != nil {
				return false, tonightAIErrorResponse("provider_unavailable"), http.StatusServiceUnavailable
			}
			return true, response, http.StatusConflict
		}
		var response tonightResponse
		if err := json.Unmarshal(receipt.Response, &response); err != nil {
			return false, tonightAIErrorResponse("provider_unavailable"), http.StatusServiceUnavailable
		}
		if response.Status == "success" {
			_, options := buildTonightAIShortlist(input)
			matched := false
			if response.Source == "ai" && len(response.Items) == 1 {
				for _, option := range options {
					if option.Item.Type == response.Items[0].Type && option.Item.ID == response.Items[0].ID && option.Item.Title == response.Items[0].Title && option.Source == response.Items[0].SourceClass {
						matched = true
						break
					}
				}
			}
			if !matched {
				return false, tonightAIErrorResponse("stale_evidence"), http.StatusConflict
			}
			var exists bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM public.simkl_tonight_impressions WHERE simkl_user_id=$1 AND source='tonight' AND request_id=$2 AND expires_at>now())`, userID, requestID).Scan(&exists); err != nil {
				return false, tonightAIErrorResponse("provider_unavailable"), http.StatusServiceUnavailable
			}
			if !exists {
				return false, tonightAIErrorResponse("stale_evidence"), http.StatusConflict
			}
		}
		if err := tx.Commit(); err != nil {
			return false, tonightAIErrorResponse("provider_unavailable"), http.StatusServiceUnavailable
		}
		return true, response, tonightAIHTTPStatus(response.Status)
	}
	if err := tx.Commit(); err != nil {
		return false, tonightAIErrorResponse("provider_unavailable"), http.StatusServiceUnavailable
	}
	return false, tonightAIErrorResponse("in_progress"), 0
}

func readTonightAIReceipt(ctx context.Context, tx *sql.Tx, userID int64, requestID uuid.UUID, lock bool) (tonightAIReceipt, error) {
	var receipt tonightAIReceipt
	query := `SELECT request_fingerprint,evidence_fingerprint,run_token,state,status,response,reservation_expires_at FROM public.simkl_tonight_ai_requests WHERE simkl_user_id=$1 AND request_id=$2`
	if lock {
		query += ` FOR UPDATE`
	}
	err := tx.QueryRowContext(ctx, query, userID, requestID).Scan(&receipt.RequestFingerprint, &receipt.EvidenceFingerprint, &receipt.RunToken, &receipt.State, &receipt.Status, &receipt.Response, &receipt.ReservationExpires)
	return receipt, err
}

func (h *Handler) persistTonightAI(ctx context.Context, r *http.Request, req tonightRequest, initial tonightAIInput, userID int64, role string, requestID uuid.UUID, requestFP, evidenceFP []byte, runToken uuid.UUID, response tonightResponse) (tonightResponse, error) {
	if err := ctx.Err(); err != nil {
		return tonightResponse{}, err
	}
	if capability := h.TonightAICapability(); capability != TonightAIAvailable {
		response = tonightAIErrorResponse(string(capability))
		_ = h.finishTonightAI(ctx, userID, requestID, runToken, "terminal", response)
		return response, errors.New("Tonight AI capability changed")
	}
	current, currentUserID, currentRole, err := h.loadTonightAIInput(r.WithContext(ctx), req)
	if err != nil || currentUserID != userID || currentRole != role {
		if ctx.Err() != nil {
			return tonightResponse{}, ctx.Err()
		}
		stale := tonightAIErrorResponse("stale_evidence")
		_ = h.finishTonightAI(ctx, userID, requestID, runToken, "terminal", stale)
		return stale, errors.New("Tonight evidence changed")
	}
	currentFP, err := tonightFingerprint(h.config.TokenEncryptKey, "ai-evidence", tonightAIEvidence(current))
	if err != nil || !hmac.Equal(currentFP, evidenceFP) {
		stale := tonightAIErrorResponse("stale_evidence")
		_ = h.finishTonightAI(ctx, userID, requestID, runToken, "terminal", stale)
		return stale, errors.New("Tonight evidence changed")
	}
	if len(response.Items) != 1 || response.Source != "ai" || response.Status != "success" {
		return tonightResponse{}, errors.New("invalid Tonight AI response")
	}
	response.ImpressionID = uuid.NewString()
	response.Items[0].CandidateImpressionID = uuid.NewString()
	if response.UpdatedAt.IsZero() {
		response.UpdatedAt = current.Discovery.UpdatedAt
	}
	response.LibraryUpdatedAt = current.LibraryUpdatedAt
	response.LibraryStale = current.LibraryStale
	responseJSON, err := json.Marshal(response)
	if err != nil {
		return tonightResponse{}, err
	}
	controls := tonightControls{MediaTypes: normalizedTonightMediaTypes(req.MediaTypes), AvailableMinutes: req.Constraints.AvailableMinutes, EpisodeCount: req.Constraints.EpisodeCount, ContentLimits: append([]string{}, req.Constraints.ContentLimits...), Together: req.Constraints.Together != nil && *req.Constraints.Together, ViewerCount: req.Constraints.ViewerCount}
	controlsJSON, _ := json.Marshal(controls)
	tasteFingerprint := []byte(nil)
	if response.TasteProfileUsed {
		tasteFingerprint, err = tonightFingerprint(h.config.TokenEncryptKey, "taste", allowedTonightAITaste(req, current.LibraryStale, controls.Together, current.Taste))
		if err != nil {
			return tonightResponse{}, err
		}
	}
	tx, authUserID, authRole, _, err := h.beginCachedLibrarySession(r.WithContext(ctx))
	if err != nil {
		return tonightResponse{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if authUserID != userID || authRole != role {
		return tonightResponse{}, errSessionInvalid
	}
	if capability := h.TonightAICapability(); capability != TonightAIAvailable {
		stale := tonightAIErrorResponse(string(capability))
		if err := finishTonightAIWithTx(ctx, tx, userID, requestID, runToken, "terminal", stale); err != nil {
			return tonightResponse{}, err
		}
		if err := tx.Commit(); err != nil {
			return tonightResponse{}, err
		}
		return stale, errors.New("Tonight AI capability changed")
	}
	latestLibrary, err := readLibrarySnapshot(ctx, tx, userID)
	if err != nil {
		return tonightResponse{}, err
	}
	latest := current
	latest.Library = latestLibrary.Items
	latest.LibraryUpdatedAt = latestLibrary.LastSuccessAt
	latest.LibraryStale = latestLibrary.LastSuccessAt == nil || (latestLibrary.LastAttemptAt != nil && latestLibrary.LastAttemptAt.After(*latestLibrary.LastSuccessAt)) || (latestLibrary.RetryAt != nil && latestLibrary.RetryAt.After(h.now().UTC()))
	together := req.Constraints.Together != nil && *req.Constraints.Together
	if req.UseTasteProfile && !together {
		var enabled bool
		latest.Taste, enabled, err = loadTasteSignals(r.WithContext(ctx), tx, userID, role)
		if err != nil {
			return tonightResponse{}, err
		}
		if !enabled {
			return tonightResponse{}, errTasteMemoryDisabled
		}
	}
	if !together {
		latest.Feedback, err = loadDirectFeedbackSignals(ctx, tx, userID, h.now())
		if err != nil {
			return tonightResponse{}, err
		}
	}
	if req.RefineFrom != nil {
		latest.Refinement, err = loadTonightRefinementSource(ctx, tx, userID, req.RefineFrom)
		if err != nil {
			return tonightResponse{}, err
		}
		if err := inheritTonightControls(&latest.Request, latest.Refinement.Controls); err != nil || validateEffectiveTonightControls(latest.Request) != nil {
			return tonightResponse{}, errors.New("Tonight refinement changed")
		}
	}
	latestEvidenceFP, err := tonightFingerprint(h.config.TokenEncryptKey, "ai-evidence", tonightAIEvidence(latest))
	if err != nil || !hmac.Equal(latestEvidenceFP, evidenceFP) {
		stale := tonightAIErrorResponse("stale_evidence")
		if err := finishTonightAIWithTx(ctx, tx, userID, requestID, runToken, "terminal", stale); err != nil {
			return tonightResponse{}, err
		}
		if err := tx.Commit(); err != nil {
			return tonightResponse{}, err
		}
		return stale, errors.New("Tonight evidence changed")
	}
	var adminID, memberID any
	if role == "admin" {
		adminID = userID
	} else {
		memberID = userID
	}
	resultID, _ := uuid.Parse(response.ImpressionID)
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.simkl_tonight_impressions (id,simkl_user_id,admin_user_id,member_user_id,request_id,request_fingerprint,taste_fingerprint,controls,response,taste_profile_used,source) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb,$10,'tonight')`, resultID, userID, adminID, memberID, requestID, requestFP, nullableBytes(tasteFingerprint), controlsJSON, responseJSON, response.TasteProfileUsed); err != nil {
		return tonightResponse{}, err
	}
	item := response.Items[0]
	itemID, err := strconv.ParseInt(item.ID, 10, 64)
	cardID, uuidErr := uuid.Parse(item.CandidateImpressionID)
	cardJSON, marshalErr := json.Marshal(item)
	if err != nil || uuidErr != nil || marshalErr != nil {
		return tonightResponse{}, errors.New("invalid Tonight AI item identity")
	}
	if err := insertRecommendationImpressionCard(ctx, tx, userID, resultID, recommendationImpressionCard{ID: cardID, MediaType: item.Type, ItemID: itemID, Position: 0, Card: cardJSON}); err != nil {
		return tonightResponse{}, err
	}
	if err := finishTonightAIWithTx(ctx, tx, userID, requestID, runToken, "completed", response); err != nil {
		return tonightResponse{}, err
	}
	if err := tx.Commit(); err != nil {
		return tonightResponse{}, err
	}
	return response, nil
}

func (h *Handler) finishTonightAI(ctx context.Context, userID int64, requestID, runToken uuid.UUID, state string, response tonightResponse) error {
	tx, err := h.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := finishTonightAIWithTx(ctx, tx, userID, requestID, runToken, state, response); err != nil {
		return err
	}
	return tx.Commit()
}

func finishTonightAIWithTx(ctx context.Context, tx *sql.Tx, userID int64, requestID, runToken uuid.UUID, state string, response tonightResponse) error {
	body, err := json.Marshal(response)
	if err != nil {
		return err
	}
	status := response.Status
	if status == "" {
		status = "provider_unavailable"
	}
	result, err := tx.ExecContext(ctx, `UPDATE public.simkl_tonight_ai_requests SET state=$4,status=$5,response=$6::jsonb WHERE simkl_user_id=$1 AND request_id=$2 AND run_token=$3 AND state='pending' AND expires_at>now()`, userID, requestID, runToken, state, status, body)
	if err != nil {
		return err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if updated != 1 {
		return errors.New("Tonight AI receipt lease was lost")
	}
	return nil
}

func (h *Handler) admitTonightAI(userID int64) bool {
	now := h.now()
	h.tonightAIMu.Lock()
	defer h.tonightAIMu.Unlock()
	instanceStarts := h.tonightAIInstanceStarts[:0]
	for _, started := range h.tonightAIInstanceStarts {
		if now.Sub(started) < time.Minute {
			instanceStarts = append(instanceStarts, started)
		}
	}
	if len(instanceStarts) >= 60 {
		h.tonightAIInstanceStarts = instanceStarts
		return false
	}
	if h.tonightAIRequests == nil {
		h.tonightAIRequests = make(map[int64][]time.Time)
	}
	starts := h.tonightAIRequests[userID]
	kept := starts[:0]
	for _, started := range starts {
		if now.Sub(started) < time.Minute {
			kept = append(kept, started)
		}
	}
	if len(kept) >= 4 {
		h.tonightAIRequests[userID] = kept
		h.tonightAIInstanceStarts = instanceStarts
		return false
	}
	h.tonightAIRequests[userID] = append(kept, now)
	h.tonightAIInstanceStarts = append(instanceStarts, now)
	return true
}

func writeTonightAI(w http.ResponseWriter, httpStatus int, response tonightResponse) {
	response.Source = "ai"
	if response.Items == nil {
		response.Items = []tonightItem{}
	}
	if response.NoFitAxes == nil {
		response.NoFitAxes = []string{}
	}
	writeJSON(w, httpStatus, response)
}

func tonightAIHTTPStatus(status string) int {
	switch status {
	case "stale_evidence", "conflict", "in_progress", "indeterminate":
		return http.StatusConflict
	case "timeout":
		return http.StatusGatewayTimeout
	case "disabled", "misconfigured", "provider_unavailable":
		return http.StatusServiceUnavailable
	default:
		return http.StatusOK
	}
}
