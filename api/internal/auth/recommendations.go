package auth

import (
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
	var response recommendationsResponse
	if h.config.RecommendationRankerEnabled {
		response = rankRecommendations(discovery, library.Items, updatedAt, libraryStale)
	} else {
		response = legacyRankRecommendations(discoveryPresentation(discovery), library.Items, updatedAt, libraryStale)
	}
	writeJSON(w, http.StatusOK, response)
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
	for _, candidate := range rankCandidates(rankingRequest{Candidates: candidates, Excluded: excluded, TypeCounts: counts, Facts: discoveryFacts(candidates)}) {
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
