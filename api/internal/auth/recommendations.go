package auth

import (
	"database/sql"
	"net/http"
	"sort"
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
	tx, userID, _, _, err := h.beginLibrarySession(r)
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
	var success, attempt, retry sql.NullTime
	if err := tx.QueryRowContext(r.Context(), `SELECT last_success_at,last_attempt_at,retry_at FROM public.simkl_library_sync WHERE simkl_user_id=$1`, userID).Scan(&success, &attempt, &retry); err != nil && err != sql.ErrNoRows {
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
	response := rankRecommendations(discovery, library.Items, nullableUTCTime(success), !success.Valid || (attempt.Valid && attempt.Time.After(success.Time)) || (retry.Valid && retry.Time.After(now)))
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
	coldStart := counts["movie"]+counts["show"]+counts["anime"] == 0
	items := make([]recommendationItem, 0, recommendationLimit)
	if coldStart {
		items = coldStartRecommendations(discovery.Sections, seen)
	} else {
		type ranked struct {
			item  discoveryItem
			score int
		}
		candidates := make([]ranked, 0)
		seenCandidates := make(map[string]struct{})
		for _, section := range discovery.Sections {
			for _, candidate := range section.Items {
				key := candidate.Type + ":" + candidate.ID
				if _, exists := seen[key]; !exists {
					if _, duplicate := seenCandidates[key]; !duplicate {
						candidates = append(candidates, ranked{item: candidate, score: counts[candidate.Type]})
						seenCandidates[key] = struct{}{}
					}
				}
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
	return recommendationsResponse{
		Source: discovery.Source, UpdatedAt: discovery.UpdatedAt.UTC(), Stale: discovery.Stale,
		LibraryUpdatedAt: libraryUpdatedAt, LibraryStale: libraryStale,
		ColdStart: coldStart, Items: items,
	}
}

func coldStartRecommendations(sections []discoverySection, excluded map[string]struct{}) []recommendationItem {
	byType := make(map[string][]discoveryItem, len(sections))
	for _, section := range sections {
		for _, item := range section.Items {
			key := item.Type + ":" + item.ID
			if _, exists := excluded[key]; !exists {
				byType[section.Type] = append(byType[section.Type], item)
			}
		}
	}
	items := make([]recommendationItem, 0, recommendationLimit)
	seen := make(map[string]struct{})
	for offset := 0; len(items) < recommendationLimit; offset++ {
		added := false
		for _, section := range sections {
			rows := byType[section.Type]
			if offset >= len(rows) {
				continue
			}
			candidate := rows[offset]
			key := candidate.Type + ":" + candidate.ID
			if _, duplicate := seen[key]; duplicate {
				continue
			}
			seen[key] = struct{}{}
			items = append(items, recommendationItem{discoveryItem: candidate, Reason: "A trending pick to get you started."})
			added = true
			if len(items) == recommendationLimit {
				break
			}
		}
		if !added {
			break
		}
	}
	return items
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
	return "Based on " + strconv.Itoa(count) + " completed or currently watching " + label + " titles."
}
