package auth

import (
	"math"
	"sort"
	"strings"
)

// Ranking weights are deliberately small and bounded: account-level type
// counts contribute at most 0.25 and optional taste contributes at most 0.60.
// The remaining order is the stable source (trending) order.
const (
	maxLibraryScore = 0.25
	maxTasteScore   = 0.60
	maxTasteWeight  = 1.0
)

// rankingRequest keeps durable account taste separate from per-request
// constraints. Constraints and verified facts are transient inputs only.
type rankingRequest struct {
	Candidates  []discoveryItem
	Excluded    map[string]struct{}
	TypeCounts  map[string]int
	Constraints rankingConstraints
	Facts       map[string]verifiedCandidateFacts
	Taste       []tasteSignal
}

type rankingConstraints struct {
	MediaType     string
	MaxRuntime    *int
	RequiredGenre string
	ReleaseFrom   *int
	ReleaseTo     *int
}

// Facts are populated only from a source that verifies the named value. A nil
// field means unknown and cannot satisfy a corresponding hard constraint.
type verifiedCandidateFacts struct {
	RuntimeMinutes *int
	Genres         []string
	ReleaseYear    *int
}

type tasteSignal struct {
	Kind   string
	Value  string
	Weight float64
}

type rankingEvidence struct {
	Kind  string
	Value int
}

type rankedCandidate struct {
	Item     discoveryItem
	Score    float64
	Evidence []rankingEvidence
	Reason   string
}

func rankCandidates(req rankingRequest) []rankedCandidate {
	counts := req.TypeCounts
	coldStart := counts["movie"]+counts["show"]+counts["anime"] == 0
	candidates := req.Candidates
	if coldStart {
		candidates = roundRobinCandidates(candidates, req.Excluded)
	}
	unique := make([]rankedCandidate, 0, len(candidates))
	seen := make(map[string]struct{}, len(req.Candidates))
	for _, item := range candidates {
		key := item.Type + ":" + item.ID
		if _, excluded := req.Excluded[key]; excluded {
			continue
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		if req.Constraints.MediaType != "" && item.Type != req.Constraints.MediaType {
			continue
		}
		facts := req.Facts[key]
		if !satisfiesHardConstraints(facts, req.Constraints) {
			continue
		}
		count := counts[item.Type]
		candidate := rankedCandidate{Item: item, Score: libraryTypeScore(count)}
		if count > 0 {
			candidate.Evidence = []rankingEvidence{{Kind: "library_type_count", Value: count}}
		}
		tasteScore := tasteMatchScore(facts, req.Taste)
		candidate.Score += tasteScore
		if tasteScore > 0 {
			candidate.Evidence = append(candidate.Evidence, rankingEvidence{Kind: "genre_preference_match", Value: 1})
		}
		for _, evidence := range candidate.Evidence {
			switch evidence.Kind {
			case "genre_preference_match":
				candidate.Reason = "Matches a genre preference you supplied."
			case "library_type_count":
				if candidate.Reason == "" {
					candidate.Reason = recommendationReason(item.Type, evidence.Value)
				}
			}
		}
		unique = append(unique, candidate)
	}
	if !coldStart || len(req.Taste) != 0 {
		sort.SliceStable(unique, func(i, j int) bool { return unique[i].Score > unique[j].Score })
	}
	return unique
}

func libraryTypeScore(count int) float64 {
	if count <= 0 {
		return 0
	}
	return maxLibraryScore * float64(min(count, 10)) / 10
}

func tasteMatchScore(facts verifiedCandidateFacts, signals []tasteSignal) float64 {
	if len(signals) == 0 || len(facts.Genres) == 0 {
		return 0
	}
	matched := 0.0
	for _, signal := range signals {
		if signal.Kind != "genre" || math.IsNaN(signal.Weight) || math.IsInf(signal.Weight, 0) || signal.Weight <= 0 {
			continue
		}
		weight := min(signal.Weight, maxTasteWeight)
		for _, genre := range facts.Genres {
			if strings.EqualFold(strings.TrimSpace(genre), strings.TrimSpace(signal.Value)) {
				matched += weight
				break
			}
		}
	}
	if matched > 1 {
		matched = 1
	}
	return matched * maxTasteScore
}

func satisfiesHardConstraints(facts verifiedCandidateFacts, constraints rankingConstraints) bool {
	if constraints.MaxRuntime != nil && (facts.RuntimeMinutes == nil || *facts.RuntimeMinutes > *constraints.MaxRuntime) {
		return false
	}
	if constraints.RequiredGenre != "" {
		found := false
		for _, genre := range facts.Genres {
			if strings.EqualFold(strings.TrimSpace(genre), strings.TrimSpace(constraints.RequiredGenre)) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if constraints.ReleaseFrom != nil && (facts.ReleaseYear == nil || *facts.ReleaseYear < *constraints.ReleaseFrom) {
		return false
	}
	if constraints.ReleaseTo != nil && (facts.ReleaseYear == nil || *facts.ReleaseYear > *constraints.ReleaseTo) {
		return false
	}
	return true
}

func roundRobinCandidates(candidates []discoveryItem, excluded map[string]struct{}) []discoveryItem {
	byType := make(map[string][]discoveryItem)
	types := make([]string, 0, 3)
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		key := candidate.Type + ":" + candidate.ID
		if _, skip := excluded[key]; skip {
			continue
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		if _, exists := byType[candidate.Type]; !exists {
			types = append(types, candidate.Type)
		}
		byType[candidate.Type] = append(byType[candidate.Type], candidate)
	}

	ordered := make([]discoveryItem, 0, len(seen))
	for offset := 0; len(ordered) < len(seen); offset++ {
		added := false
		for _, mediaType := range types {
			if offset < len(byType[mediaType]) {
				ordered = append(ordered, byType[mediaType][offset])
				added = true
			}
		}
		if !added {
			break
		}
	}
	return ordered
}
