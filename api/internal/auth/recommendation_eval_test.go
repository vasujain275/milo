package auth

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

type evaluationCorpus struct {
	Seed      int                  `json:"seed"`
	Scenarios []evaluationScenario `json:"scenarios"`
}
type evaluationScenario struct {
	ID          string                `json:"id"`
	MediaType   string                `json:"media_type"`
	Candidates  []evaluationCandidate `json:"candidates"`
	Relevant    []string              `json:"relevant_ids"`
	Constraints evaluationConstraints `json:"constraints"`
	Taste       []evaluationTaste     `json:"taste_signals"`
	NoMatch     bool                  `json:"expected_no_feasible_match"`
}
type evaluationConstraints struct {
	MediaType  string  `json:"media_type"`
	MaxRuntime *int    `json:"max_runtime_minutes"`
	Genre      *string `json:"genre"`
}
type evaluationTaste struct {
	Kind   string  `json:"kind"`
	Value  string  `json:"value"`
	Weight float64 `json:"weight"`
}
type evaluationCandidate struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Title    string   `json:"title"`
	Runtime  *int     `json:"runtime_minutes"`
	Genres   []string `json:"genres"`
	Position int      `json:"trending_position"`
}

func TestRecommendationEvaluationCorpus(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "recommendation_eval_v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var corpus evaluationCorpus
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	if corpus.Seed != 417 || len(corpus.Scenarios) != 12 {
		t.Fatalf("seed/scenario count = %d/%d", corpus.Seed, len(corpus.Scenarios))
	}
	counts := map[string]int{}
	seenSparseTaste, seenMissingRuntime, seenMissingGenres, seenNoMatch, seenGenreConstraint := false, false, false, false, false
	var trendTop1, rankTop1, trendNDCG, rankNDCG float64
	hardViolations := 0
	for _, s := range corpus.Scenarios {
		counts[s.MediaType]++
		if s.Constraints.MediaType != s.MediaType || len(s.Candidates) != 20 || len(s.Relevant) == 0 {
			t.Fatalf("%s invalid typed constraints/candidate/label count", s.ID)
		}
		if s.Constraints.Genre != nil {
			seenGenreConstraint = true
		}
		if len(s.Taste) == 0 {
			seenSparseTaste = true
		}
		for _, signal := range s.Taste {
			if signal.Kind != "genre" || signal.Value == "" || signal.Weight <= 0 || signal.Weight > 1 {
				t.Fatalf("%s has invalid taste signal", s.ID)
			}
		}
		items := make([]discoveryItem, len(s.Candidates))
		byID := make(map[string]evaluationCandidate, len(s.Candidates))
		feasible := false
		for i, c := range s.Candidates {
			if c.Type != s.MediaType || c.Position != i {
				t.Fatalf("%s candidate %s has invalid type/order", s.ID, c.ID)
			}
			items[i] = discoveryItem{ID: c.ID, Type: c.Type, Title: c.Title}
			byID[c.ID] = c
			if c.Runtime == nil {
				seenMissingRuntime = true
			}
			if c.Genres == nil {
				seenMissingGenres = true
			}
			feasible = feasible || meetsEvaluationConstraints(c, s.Constraints)
		}
		for _, id := range s.Relevant {
			if _, ok := byID[id]; !ok {
				t.Fatalf("%s relevant ID %q is outside candidate pool", s.ID, id)
			}
		}
		if feasible == s.NoMatch {
			t.Fatalf("%s expected_no_feasible_match=%t but feasibility=%t", s.ID, s.NoMatch, feasible)
		}
		seenNoMatch = seenNoMatch || s.NoMatch
		// Both paths receive the same trending-ordered pool and the production response cap.
		trending := items[:recommendationLimit]
		base := evaluateOrder(ids(trending), s.Relevant)
		got := rankRecommendations(discoveryResponse{Sections: []discoverySection{{Type: s.MediaType, Items: items}}}, nil, nil, false)
		if len(got.Items) > recommendationLimit {
			t.Fatalf("%s returned %d items", s.ID, len(got.Items))
		}
		again := rankRecommendations(discoveryResponse{Sections: []discoverySection{{Type: s.MediaType, Items: items}}}, nil, nil, false)
		if !equalItems(got.Items, again.Items) {
			t.Fatalf("%s ranking is not deterministic", s.ID)
		}
		ordered := make([]string, len(got.Items))
		for i, item := range got.Items {
			ordered[i] = item.ID
			c := byID[item.ID]
			if !meetsEvaluationConstraints(c, s.Constraints) {
				hardViolations++
			}
		}
		ranked := evaluateOrder(ordered, s.Relevant)
		trendTop1 += base.top1
		rankTop1 += ranked.top1
		trendNDCG += base.ndcg
		rankNDCG += ranked.ndcg
	}
	if !seenSparseTaste || !seenMissingRuntime || !seenMissingGenres || !seenNoMatch || !seenGenreConstraint {
		t.Fatal("corpus lacks sparse taste, missing runtime/genre, no-match, or genre-constraint coverage")
	}
	for _, media := range []string{"movie", "show", "anime"} {
		if counts[media] != 4 {
			t.Fatalf("%s scenarios = %d", media, counts[media])
		}
	}
	n := float64(len(corpus.Scenarios))
	t.Logf("synthetic trending baseline top1=%.2f NDCG@5=%.3f; current ranker top1=%.2f NDCG@5=%.3f; hard violations=%d; reason/evidence agreement=n/a (current API has no evidence)", trendTop1/n, trendNDCG/n, rankTop1/n, rankNDCG/n, hardViolations)
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func meetsEvaluationConstraints(candidate evaluationCandidate, constraints evaluationConstraints) bool {
	if candidate.Type != constraints.MediaType {
		return false
	}
	if constraints.MaxRuntime != nil && (candidate.Runtime == nil || *candidate.Runtime > *constraints.MaxRuntime) {
		return false
	}
	if constraints.Genre != nil && (candidate.Genres == nil || !containsString(candidate.Genres, *constraints.Genre)) {
		return false
	}
	return true
}

type evaluationMetrics struct{ top1, ndcg float64 }

func evaluateOrder(order, relevant []string) evaluationMetrics {
	labels := map[string]bool{}
	for _, id := range relevant {
		labels[id] = true
	}
	var m evaluationMetrics
	if len(order) > 0 && labels[order[0]] {
		m.top1 = 1
	}
	for i, id := range order {
		if i == 5 {
			break
		}
		if labels[id] {
			m.ndcg += 1 / math.Log2(float64(i+2))
		}
	}
	ideal := 0.0
	for i := 0; i < len(relevant) && i < 5; i++ {
		ideal += 1 / math.Log2(float64(i+2))
	}
	if ideal > 0 {
		m.ndcg /= ideal
	}
	return m
}
func ids(items []discoveryItem) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.ID
	}
	return out
}
func equalItems(a, b []recommendationItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
