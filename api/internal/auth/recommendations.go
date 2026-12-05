package auth

import (
	"net/http"
	"strconv"
	"time"
)

const recommendationLimit = 12

type recommendationItem struct {
	discoveryItem
	Reason string `json:"reason"`
}

type recommendationsResponse struct {
	Source           string               `json:"source"`
	UpdatedAt        time.Time            `json:"updated_at"`
	Stale            bool                 `json:"stale"`
	LibraryUpdatedAt *time.Time           `json:"library_updated_at"`
	LibraryStale     bool                 `json:"library_stale"`
	ColdStart        bool                 `json:"cold_start"`
	Items            []recommendationItem `json:"items"`
}

func (h *Handler) Recommendations(w http.ResponseWriter, r *http.Request) {
	tx, userID, _, _, err := h.beginCachedLibrarySession(r)
	if err != nil {
		h.writeLibraryAuthError(w, err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	library, err := readLibrarySnapshot(r.Context(), tx, userID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "recommendations_unavailable")
		return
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
	now := h.now().UTC()
	updatedAt := library.LastSuccessAt
	libraryStale := updatedAt == nil ||
		(library.LastAttemptAt != nil && library.LastAttemptAt.After(*updatedAt)) ||
		(library.RetryAt != nil && library.RetryAt.After(now))
	response := rankRecommendations(discovery, library.Items, updatedAt, libraryStale)
	writeJSON(w, http.StatusOK, response)
}

func rankRecommendations(discovery discoveryResponse, library []libraryItem, libraryUpdatedAt *time.Time, libraryStale bool) recommendationsResponse {
	counts := map[string]int{"movie": 0, "show": 0, "anime": 0}
	seen := make(map[string]struct{}, len(library))
	for _, item := range library {
		seen[item.Type+":"+item.ID] = struct{}{}
		if item.Status == "completed" || item.Status == "watching" {
			counts[item.Type]++
		}
	}
	return rankRecommendationsWithCounts(discovery, seen, counts, libraryUpdatedAt, libraryStale)
}

func rankRecommendationsWithCounts(discovery discoveryResponse, excluded map[string]struct{}, counts map[string]int, libraryUpdatedAt *time.Time, libraryStale bool) recommendationsResponse {
	coldStart := counts["movie"]+counts["show"]+counts["anime"] == 0
	items := make([]recommendationItem, 0, recommendationLimit)
	candidates := make([]discoveryItem, 0)
	for _, section := range discovery.Sections {
		candidates = append(candidates, section.Items...)
	}
	for _, candidate := range rankCandidates(rankingRequest{Candidates: candidates, Excluded: excluded, TypeCounts: counts}) {
		reason := candidate.Reason
		if reason == "" && coldStart {
			reason = "A trending pick to get you started."
		} else if reason == "" {
			reason = "A trending SIMKL pick."
		}
		items = append(items, recommendationItem{discoveryItem: candidate.Item, Reason: reason})
		if len(items) == recommendationLimit {
			break
		}
	}
	return recommendationsResponse{
		Source: discovery.Source, UpdatedAt: discovery.UpdatedAt.UTC(), Stale: discovery.Stale,
		LibraryUpdatedAt: libraryUpdatedAt, LibraryStale: libraryStale,
		ColdStart: coldStart, Items: items,
	}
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
