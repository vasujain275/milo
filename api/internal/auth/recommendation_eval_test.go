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
	var rankTop1Feasible, attainableTop1 float64
	feasibleScenarios, feasibleRelevantScenarios, noMatchScenarios := 0, 0, 0
	hardViolations, trendingHardViolations := 0, 0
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
		facts := make(map[string]verifiedCandidateFacts, len(s.Candidates))
		byID := make(map[string]evaluationCandidate, len(s.Candidates))
		fullPoolFeasible := false
		for i, c := range s.Candidates {
			if c.Type != s.MediaType || c.Position != i {
				t.Fatalf("%s candidate %s has invalid type/order", s.ID, c.ID)
			}
			items[i] = discoveryItem{ID: c.ID, Type: c.Type, Title: c.Title}
			facts[c.Type+":"+c.ID] = verifiedCandidateFacts{RuntimeMinutes: c.Runtime, Genres: c.Genres}
			byID[c.ID] = c
			if c.Runtime == nil {
				seenMissingRuntime = true
			}
			if c.Genres == nil {
				seenMissingGenres = true
			}
			fullPoolFeasible = fullPoolFeasible || meetsEvaluationConstraints(c, s.Constraints)
		}
		for _, id := range s.Relevant {
			if _, ok := byID[id]; !ok {
				t.Fatalf("%s relevant ID %q is outside candidate pool", s.ID, id)
			}
		}
		if fullPoolFeasible == s.NoMatch {
			t.Fatalf("%s expected_no_feasible_match=%t but 20-candidate feasibility=%t", s.ID, s.NoMatch, fullPoolFeasible)
		}
		seenNoMatch = seenNoMatch || s.NoMatch
		// Historical v1 compares identical first-12 candidate inputs. All 20
		// authored records remain validated above; wider-pool evaluation is deferred.
		trending := items[:recommendationLimit]
		poolFeasible := false
		poolFeasibleRelevant := false
		for _, item := range trending {
			candidate := byID[item.ID]
			if meetsEvaluationConstraints(candidate, s.Constraints) {
				poolFeasible = true
				if containsString(s.Relevant, candidate.ID) {
					poolFeasibleRelevant = true
				}
			}
		}
		if poolFeasible {
			feasibleScenarios++
			if poolFeasibleRelevant {
				feasibleRelevantScenarios++
				attainableTop1++
			}
		} else {
			noMatchScenarios++
		}
		base := evaluateOrder(ids(trending), s.Relevant)
		for _, item := range trending {
			if !meetsEvaluationConstraints(byID[item.ID], s.Constraints) {
				trendingHardViolations++
			}
		}
		constraints := rankingConstraints{MediaType: s.Constraints.MediaType, MaxRuntime: s.Constraints.MaxRuntime}
		if s.Constraints.Genre != nil {
			constraints.RequiredGenre = *s.Constraints.Genre
		}
		taste := make([]tasteSignal, len(s.Taste))
		for i, signal := range s.Taste {
			taste[i] = tasteSignal{Kind: signal.Kind, Value: signal.Value, Weight: signal.Weight}
		}
		ranked := rankCandidates(rankingRequest{Candidates: trending, Facts: facts, Constraints: constraints, Taste: taste})
		if len(ranked) > recommendationLimit {
			ranked = ranked[:recommendationLimit]
		}
		again := rankCandidates(rankingRequest{Candidates: trending, Facts: facts, Constraints: constraints, Taste: taste})
		if len(again) > recommendationLimit {
			again = again[:recommendationLimit]
		}
		if len(ranked) != len(again) {
			t.Fatalf("%s ranking is not deterministic", s.ID)
		}
		ordered := make([]string, len(ranked))
		for i, candidate := range ranked {
			ordered[i] = candidate.Item.ID
			if candidate.Item != again[i].Item || candidate.Score != again[i].Score {
				t.Fatalf("%s ranking changed on replay", s.ID)
			}
			c := byID[candidate.Item.ID]
			if !meetsEvaluationConstraints(c, s.Constraints) {
				hardViolations++
			}
		}
		metrics := evaluateOrder(ordered, s.Relevant)
		if poolFeasible {
			if len(ordered) > 0 && containsString(s.Relevant, ordered[0]) {
				rankTop1Feasible++
			}
		}
		trendTop1 += base.top1
		rankTop1 += metrics.top1
		trendNDCG += base.ndcg
		rankNDCG += metrics.ndcg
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
	t.Logf("synthetic 12-scenario top1/NDCG@5 (same first 12 of 20 candidates; no-match-in-prefix scenarios count as misses): trending=%.2f/%.3f; ranker=%.2f/%.3f; hard violations: trending=%d ranker=%d", trendTop1/n, trendNDCG/n, rankTop1/n, rankNDCG/n, trendingHardViolations, hardViolations)
	feasibleDenominator := float64(feasibleScenarios)
	if feasibleDenominator == 0 {
		feasibleDenominator = 1
	}
	t.Logf("first-12 hard-constraint oracle: no-match=%d, feasible=%d, feasible with any relevant candidate=%d/%d; attainable top1 ceiling=%.2f over all 12; ranker top1 among feasible prefixes=%.2f over %d", noMatchScenarios, feasibleScenarios, feasibleRelevantScenarios, feasibleScenarios, attainableTop1/n, rankTop1Feasible/feasibleDenominator, feasibleScenarios)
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
