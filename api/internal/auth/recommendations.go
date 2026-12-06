package auth

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"
)

const recommendationLimit = 12

type recommendationItem struct {
	discoveryItem
	Reason                string   `json:"reason"`
	ReasonKey             string   `json:"reason_key,omitempty"`
	EvidenceIDs           []string `json:"evidence_ids,omitempty"`
	CandidateImpressionID string   `json:"candidate_impression_id,omitempty"`
}

type recommendationsResponse struct {
	ImpressionID     string               `json:"impression_id,omitempty"`
	Source           string               `json:"source"`
	UpdatedAt        time.Time            `json:"updated_at"`
	Stale            bool                 `json:"stale"`
	LibraryUpdatedAt *time.Time           `json:"library_updated_at"`
	LibraryStale     bool                 `json:"library_stale"`
	ColdStart        bool                 `json:"cold_start"`
	Items            []recommendationItem `json:"items"`
}

func (h *Handler) Recommendations(w http.ResponseWriter, r *http.Request) {
	requestID, keyed, ok := recommendationRequestID(w, r)
	if !ok {
		return
	}
	fingerprint, err := tonightFingerprint(h.config.TokenEncryptKey, "discover-request", h.config.RecommendationRankerEnabled)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
		return
	}
	tx, userID, role, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	if keyed {
		stored, lookupErr := getRecommendationImpressionByRequest(r.Context(), tx, userID, "discover", requestID)
		if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
			writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
			return
		}
		if lookupErr == nil {
			replayed, status := h.replayDiscover(r, tx, userID, role, stored, fingerprint)
			if status != 0 {
				writeDiscoverReplayError(w, status)
				return
			}
			if err := tx.Commit(); err != nil {
				writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
				return
			}
			writeJSON(w, http.StatusOK, replayed)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
		return
	}
	discovery, err := h.discoverySnapshot(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
		return
	}
	writeTx, writeUserID, writeRole, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = writeTx.Rollback() }()
	if writeUserID != userID || writeRole != role {
		h.writeLibraryAuthError(w, errSessionInvalid)
		return
	}
	if keyed {
		stored, lookupErr := getRecommendationImpressionByRequest(r.Context(), writeTx, userID, "discover", requestID)
		if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
			writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
			return
		}
		if lookupErr == nil {
			replayed, status := h.replayDiscover(r, writeTx, userID, role, stored, fingerprint)
			if status != 0 {
				writeDiscoverReplayError(w, status)
				return
			}
			if err := writeTx.Commit(); err != nil {
				writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
				return
			}
			writeJSON(w, http.StatusOK, replayed)
			return
		}
	}
	library, err := readLibrarySnapshot(r.Context(), writeTx, userID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
		return
	}
	var taste []tasteSignal
	var feedback []directFeedbackSignal
	var tasteMemoryEnabled bool
	if h.config.RecommendationRankerEnabled {
		taste, tasteMemoryEnabled, err = loadTasteSignals(r, writeTx, userID, role)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
			return
		}
		feedback, err = loadDirectFeedbackSignals(r.Context(), writeTx, userID, h.now())
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
			return
		}
	}
	now := h.now().UTC()
	updatedAt := library.LastSuccessAt
	libraryStale := updatedAt == nil ||
		(library.LastAttemptAt != nil && library.LastAttemptAt.After(*updatedAt)) ||
		(library.RetryAt != nil && library.RetryAt.After(now))
	var response recommendationsResponse
	if h.config.RecommendationRankerEnabled {
		response = rankRecommendationsWithTasteAndFeedback(discovery, library.Items, updatedAt, libraryStale, taste, feedback)
	} else {
		response = legacyRankRecommendations(discoveryPresentation(discovery), library.Items, updatedAt, libraryStale)
	}
	impressionID := uuid.New()
	response.ImpressionID = impressionID.String()
	cards := make([]recommendationImpressionCard, 0, len(response.Items))
	for i := range response.Items {
		cardID := uuid.New()
		response.Items[i].CandidateImpressionID = cardID.String()
		itemID, parseErr := strconv.ParseInt(response.Items[i].ID, 10, 64)
		cardJSON, marshalErr := json.Marshal(response.Items[i])
		if parseErr != nil || marshalErr != nil {
			writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
			return
		}
		cards = append(cards, recommendationImpressionCard{ID: cardID, MediaType: response.Items[i].Type, ItemID: itemID, Position: int16(i), Card: cardJSON})
	}
	responseJSON, err := json.Marshal(response)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
		return
	}
	tasteUsed := h.config.RecommendationRankerEnabled && tasteMemoryEnabled
	var tasteFingerprint []byte
	if tasteUsed {
		latestFingerprint, fpErr := tonightFingerprint(h.config.TokenEncryptKey, "taste", taste)
		if fpErr != nil {
			writeError(w, http.StatusConflict, "recommendation_request_conflict")
			return
		}
		tasteFingerprint = latestFingerprint
	}
	storedResponse := json.RawMessage(`{}`)
	if keyed {
		storedResponse = responseJSON
	}
	if !keyed {
		requestID = impressionID
	}
	if err := createRecommendationImpression(r.Context(), writeTx, userID, role, "discover", impressionID, requestID, fingerprint, tasteFingerprint, tasteUsed, json.RawMessage(`{}`), storedResponse, cards); err != nil {
		writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
		return
	}
	if err := writeTx.Commit(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, response)
	h.recommendationTelemetry.recordRecommendations(
		RecommendationCohort(h.config.RecommendationRankerEnabled, tasteMemoryEnabled),
		tasteMemoryEnabled, len(taste), response,
	)
}

func writeDiscoverReplayError(w http.ResponseWriter, status int) {
	if status == http.StatusServiceUnavailable {
		writeError(w, status, "recommendations_unavailable")
		return
	}
	writeError(w, status, "recommendation_request_conflict")
}

func recommendationRequestID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool, bool) {
	values, exists := r.URL.Query()["request_id"]
	if !exists {
		return uuid.Nil, false, true
	}
	if len(values) != 1 {
		writeError(w, http.StatusBadRequest, "invalid_request_id")
		return uuid.Nil, false, false
	}
	requestID, err := uuid.Parse(values[0])
	if err != nil || requestID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid_request_id")
		return uuid.Nil, false, false
	}
	return requestID, true, true
}

func (h *Handler) replayDiscover(r *http.Request, tx *sql.Tx, userID int64, role string, stored recommendationImpressionStored, fingerprint []byte) (recommendationsResponse, int) {
	var response recommendationsResponse
	if !equalBytes(stored.RequestFingerprint, fingerprint) {
		return response, http.StatusConflict
	}
	if stored.TasteProfileUsed {
		if !h.config.RecommendationRankerEnabled {
			return response, http.StatusConflict
		}
		latestTaste, enabled, err := loadTasteSignals(r, tx, userID, role)
		if err != nil {
			return response, http.StatusServiceUnavailable
		}
		latestFingerprint, err := tonightFingerprint(h.config.TokenEncryptKey, "taste", latestTaste)
		if err != nil || !enabled || !equalBytes(latestFingerprint, stored.TasteFingerprint) {
			return response, http.StatusConflict
		}
	}
	if err := json.Unmarshal(stored.Response, &response); err != nil {
		return response, http.StatusServiceUnavailable
	}
	return response, 0
}

func equalBytes(a, b []byte) bool {
	return len(a) == len(b) && subtle.ConstantTimeCompare(a, b) == 1
}

// legacyRankRecommendations preserves the pre-shared-ranker order for rollback.
func legacyRankRecommendations(discovery discoveryResponse, library []libraryItem, libraryUpdatedAt *time.Time, libraryStale bool) recommendationsResponse {
	counts := map[string]int{"movie": 0, "show": 0, "anime": 0}
	seen := make(map[string]struct{}, len(library))
	for _, item := range library {
		seen[item.Type+":"+item.ID] = struct{}{}
		if item.Status == "completed" || item.Status == "watching" {
			counts[item.Type]++
		}
	}
	coldStart := counts["movie"]+counts["show"]+counts["anime"] == 0
	items := make([]recommendationItem, 0, recommendationLimit)
	if coldStart {
		byType := make(map[string][]discoveryItem, len(discovery.Sections))
		for _, section := range discovery.Sections {
			for _, item := range section.Items {
				if _, excluded := seen[item.Type+":"+item.ID]; !excluded {
					byType[section.Type] = append(byType[section.Type], item)
				}
			}
		}
		addedIDs := make(map[string]struct{})
		for offset := 0; len(items) < recommendationLimit; offset++ {
			added := false
			for _, section := range discovery.Sections {
				rows := byType[section.Type]
				if offset >= len(rows) {
					continue
				}
				item := rows[offset]
				key := item.Type + ":" + item.ID
				if _, duplicate := addedIDs[key]; duplicate {
					continue
				}
				addedIDs[key] = struct{}{}
				items = append(items, recommendationItem{discoveryItem: item, Reason: "A trending pick to get you started."})
				added = true
				if len(items) == recommendationLimit {
					break
				}
			}
			if !added {
				break
			}
		}
	} else {
		type candidate struct {
			item  discoveryItem
			score int
		}
		candidates := make([]candidate, 0)
		seenCandidates := make(map[string]struct{})
		for _, section := range discovery.Sections {
			for _, item := range section.Items {
				key := item.Type + ":" + item.ID
				if _, excluded := seen[key]; excluded {
					continue
				}
				if _, duplicate := seenCandidates[key]; duplicate {
					continue
				}
				candidates = append(candidates, candidate{item, counts[item.Type]})
				seenCandidates[key] = struct{}{}
			}
		}
		sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
		for _, candidate := range candidates {
			items = append(items, recommendationItem{discoveryItem: candidate.item, Reason: recommendationReason(candidate.item.Type, candidate.score)})
			if len(items) == recommendationLimit {
				break
			}
		}
	}
	return recommendationsResponse{Source: discovery.Source, UpdatedAt: discovery.UpdatedAt.UTC(), Stale: discovery.Stale, LibraryUpdatedAt: libraryUpdatedAt, LibraryStale: libraryStale, ColdStart: coldStart, Items: items}
}

func rankRecommendations(discovery discoveryResponse, library []libraryItem, libraryUpdatedAt *time.Time, libraryStale bool) recommendationsResponse {
	seen, counts := recommendationLibrarySignals(library)
	return rankRecommendationsWithCounts(discovery, seen, counts, libraryUpdatedAt, libraryStale)
}

func recommendationLibrarySignals(library []libraryItem) (map[string]struct{}, map[string]int) {
	counts := map[string]int{"movie": 0, "show": 0, "anime": 0}
	seen := make(map[string]struct{}, len(library))
	for _, item := range library {
		seen[item.Type+":"+item.ID] = struct{}{}
		if item.Status == "completed" || item.Status == "watching" {
			counts[item.Type]++
		}
	}
	return seen, counts
}

func rankRecommendationsWithCounts(discovery discoveryResponse, excluded map[string]struct{}, counts map[string]int, libraryUpdatedAt *time.Time, libraryStale bool) recommendationsResponse {
	return rankRecommendationsWithCountsAndTaste(discovery, excluded, counts, libraryUpdatedAt, libraryStale, nil)
}

func rankRecommendationsWithCountsAndTaste(discovery discoveryResponse, excluded map[string]struct{}, counts map[string]int, libraryUpdatedAt *time.Time, libraryStale bool, taste []tasteSignal) recommendationsResponse {
	return rankRecommendationsWithCountsAndTasteAndFeedback(discovery, excluded, counts, libraryUpdatedAt, libraryStale, taste, nil)
}

func rankRecommendationsWithCountsAndTasteAndFeedback(discovery discoveryResponse, excluded map[string]struct{}, counts map[string]int, libraryUpdatedAt *time.Time, libraryStale bool, taste []tasteSignal, feedback []directFeedbackSignal) recommendationsResponse {
	items := rankRecommendationItems(discovery, excluded, counts, taste, feedback)
	return recommendationsResponse{
		Source: discovery.Source, UpdatedAt: discovery.UpdatedAt.UTC(), Stale: discovery.Stale,
		LibraryUpdatedAt: libraryUpdatedAt, LibraryStale: libraryStale,
		ColdStart: counts["movie"]+counts["show"]+counts["anime"] == 0,
		Items:     items[:min(len(items), recommendationLimit)],
	}
}

func rankRecommendationItems(discovery discoveryResponse, excluded map[string]struct{}, counts map[string]int, taste []tasteSignal, feedback []directFeedbackSignal) []recommendationItem {
	coldStart := counts["movie"]+counts["show"]+counts["anime"] == 0
	items := make([]recommendationItem, 0)
	candidates := make([]discoveryItem, 0)
	for _, section := range discovery.Sections {
		candidates = append(candidates, section.Items...)
	}
	for _, candidate := range rankCandidates(rankingRequest{Candidates: candidates, Excluded: excluded, TypeCounts: counts, Facts: discoveryFacts(candidates), Taste: taste, Feedback: feedback}) {
		reason := candidate.Reason
		if reason == "" && coldStart {
			reason = "A trending pick to get you started."
		} else if reason == "" {
			reason = "A trending SIMKL pick."
		}
		evidenceIDs := make([]string, 0, len(candidate.Evidence))
		for _, evidence := range candidate.Evidence {
			if evidence.ID != "" {
				evidenceIDs = append(evidenceIDs, evidence.ID)
			}
		}
		items = append(items, recommendationItem{discoveryItem: candidate.Item, Reason: reason, ReasonKey: candidate.ReasonKey, EvidenceIDs: evidenceIDs})
	}
	return items
}

func rankRecommendationsWithTasteAndFeedback(discovery discoveryResponse, library []libraryItem, libraryUpdatedAt *time.Time, libraryStale bool, taste []tasteSignal, feedback []directFeedbackSignal) recommendationsResponse {
	seen, counts := recommendationLibrarySignals(library)
	return rankRecommendationsWithCountsAndTasteAndFeedback(discovery, seen, counts, libraryUpdatedAt, libraryStale, taste, feedback)
}

func discoveryFacts(candidates []discoveryItem) map[string]verifiedCandidateFacts {
	facts := make(map[string]verifiedCandidateFacts, len(candidates))
	for _, item := range candidates {
		if (item.genres == nil || len(*item.genres) == 0) && item.runtimeMinutes == nil && item.Year == nil {
			continue
		}
		facts[item.Type+":"+item.ID] = verifiedCandidateFacts{
			Genres:         cloneGenreValues(item.genres),
			RuntimeMinutes: item.runtimeMinutes,
			ReleaseYear:    item.Year,
		}
	}
	return facts
}

func cloneGenreValues(genres *[]string) []string {
	if genres == nil {
		return nil
	}
	return append([]string(nil), (*genres)...)
}

func recommendationReason(mediaType string, count int) string {
	if count <= 0 {
		return "A trending SIMKL pick."
	}
	label := mediaType
	switch mediaType {
	case "movie":
		label = "movie"
	case "show":
		label = "show"
	case "anime":
		label = "anime"
	}
	titleNoun := "titles"
	if count == 1 {
		titleNoun = "title"
	}
	return "Based on " + strconv.Itoa(count) + " completed or currently watching " + label + " " + titleNoun + "."
}
