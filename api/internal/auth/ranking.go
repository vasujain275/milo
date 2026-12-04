package auth

import "sort"

// Ranking inputs keep private taste separate from session constraints so callers
// can omit account signals without changing the candidate contract.
type rankingRequest struct {
	Candidates []discoveryItem
	Excluded   map[string]struct{}
	TypeCounts map[string]int
}

type rankingEvidence struct {
	Kind  string
	Value int
}

type rankedCandidate struct {
	Item     discoveryItem
	Score    int
	Evidence []rankingEvidence
	Reason   string
}

func rankCandidates(req rankingRequest) []rankedCandidate {
	candidates := req.Candidates
	coldStart := req.TypeCounts["movie"]+req.TypeCounts["show"]+req.TypeCounts["anime"] == 0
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
		count := req.TypeCounts[item.Type]
		candidate := rankedCandidate{Item: item, Score: count}
		if count > 0 {
			candidate.Evidence = []rankingEvidence{{Kind: "library_type_count", Value: count}}
		}
		candidate.Reason = recommendationReason(item.Type, count)
		if coldStart {
			candidate.Reason = "A trending pick to get you started."
		}
		unique = append(unique, candidate)
	}
	if !coldStart {
		sort.SliceStable(unique, func(i, j int) bool { return unique[i].Score > unique[j].Score })
	}
	return unique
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
