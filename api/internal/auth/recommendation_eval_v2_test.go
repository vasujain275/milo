package auth

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

type evaluationCorpusV2 struct {
	Version    int                    `json:"version"`
	Provenance evaluationProvenanceV2 `json:"provenance"`
	Scenarios  []evaluationScenarioV2 `json:"scenarios"`
}

type evaluationProvenanceV2 struct {
	Source        string `json:"source"`
	FeaturePolicy string `json:"feature_policy"`
	LabelPolicy   string `json:"label_policy"`
}

type evaluationScenarioV2 struct {
	ID          string                  `json:"id"`
	MediaType   string                  `json:"media_type"`
	ViewerBrief string                  `json:"viewer_brief"`
	Taste       []evaluationTasteV2     `json:"taste_signals"`
	Constraints evaluationConstraints   `json:"constraints"`
	Candidates  []evaluationCandidateV2 `json:"candidates"`
	Judgments   []evaluationJudgmentV2  `json:"judgments"`
	NoMatch     bool                    `json:"expected_no_feasible_match"`
	Abstention  evaluationAbstentionV2  `json:"abstention"`
}

type evaluationTasteV2 struct {
	Kind   string  `json:"kind"`
	Value  string  `json:"value"`
	Weight float64 `json:"weight"`
}

type evaluationCandidateV2 struct {
	ID       string   `json:"id"`
	SIMKLID  string   `json:"simkl_id"`
	Type     string   `json:"type"`
	Title    string   `json:"title"`
	Runtime  *int     `json:"runtime_minutes"`
	Genres   []string `json:"genres"`
	Position int      `json:"trending_position"`
}

type evaluationJudgmentV2 struct {
	SIMKLID   string `json:"simkl_id"`
	Grade     int    `json:"grade"`
	Rationale string `json:"rationale"`
}

type evaluationAbstentionV2 struct {
	Expected bool   `json:"expected"`
	Reason   string `json:"reason"`
}

func TestRecommendationEvaluationCorpusV2(t *testing.T) {
	evaluateRecommendationCorpusV2(t, "recommendation_eval_v2.json", 2, 12, false)
}

func TestRecommendationEvaluationCorpusV3(t *testing.T) {
	evaluateRecommendationCorpusV2(t, "recommendation_eval_v3.json", 2, 21, true)
}

func evaluateRecommendationCorpusV2(t *testing.T, filename string, version, expectedScenarios int, allowFeasibleNoRelevant bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", filename))
	if err != nil {
		t.Fatal(err)
	}
	var corpus evaluationCorpusV2
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	if corpus.Version != version || len(corpus.Scenarios) != expectedScenarios || !strings.Contains(strings.ToLower(corpus.Provenance.Source), "synthetic") || strings.TrimSpace(corpus.Provenance.LabelPolicy) == "" {
		t.Fatalf("unexpected v2 corpus header: version=%d scenarios=%d provenance=%+v", corpus.Version, len(corpus.Scenarios), corpus.Provenance)
	}

	var totals evaluationTotalsV2
	var coldStart evaluationTotalsV2
	mediaCounts := map[string]int{}
	for _, scenario := range corpus.Scenarios {
		metrics := evaluateScenarioV2(t, scenario, allowFeasibleNoRelevant)
		mediaCounts[scenario.MediaType]++
		totals.add(metrics)
		if len(scenario.Taste) == 0 {
			coldStart.add(metrics)
		}
	}
	for _, mediaType := range []string{"movie", "show", "anime"} {
		if mediaCounts[mediaType] == 0 {
			t.Fatalf("%s corpus has no %s scenarios", filename, mediaType)
		}
	}
	if totals.scenarios == 0 {
		t.Fatal("v2 corpus has no scenarios")
	}

	n := float64(totals.scenarios)
	feasible := float64(totals.feasibleScenarios)
	if feasible == 0 {
		t.Fatal("v2 corpus has no feasible first-12 scenario")
	}
	t.Logf("%s (%d scenarios, identical first-12 pool): top1/NDCG@5 raw trending=%.3f/%.3f; constraint-filtered trending=%.3f/%.3f; ranker=%.3f/%.3f; hard violations raw=%d/%d (%.3f), filtered=%d/%d (%.3f), ranker=%d/%d (%.3f)",
		filename,
		totals.scenarios,
		totals.trending.top1/n, totals.trending.ndcg/n,
		totals.filteredTrending.top1/n, totals.filteredTrending.ndcg/n,
		totals.ranker.top1/n, totals.ranker.ndcg/n,
		totals.trendingViolations, totals.trendingCandidates, float64(totals.trendingViolations)/float64(totals.trendingCandidates),
		totals.filteredTrendingViolations, totals.filteredTrendingCandidates, float64(totals.filteredTrendingViolations)/float64(totals.filteredTrendingCandidates),
		totals.rankerViolations, totals.rankerCandidates, float64(totals.rankerViolations)/float64(totals.rankerCandidates))
	t.Logf("first-12 feasibility: feasible=%d/%d with relevant=%d; scenarios with a relevant candidate in pool=%d/%d (%.3f); empty ranker results=%d/%d; abstention expected=%d predicted=%d correct=%d/%d",
		totals.feasibleScenarios, totals.scenarios, totals.feasibleRelevant,
		totals.coveredScenarios, totals.scenarios, float64(totals.coveredScenarios)/n, totals.emptyResults, totals.scenarios,
		totals.expectedAbstentions, totals.predictedAbstentions, totals.correctAbstentions, totals.scenarios)
	t.Logf("top1 all-scenario rate=%.3f over %d; ranker top1 among feasible scenarios=%.3f over %d; feasible relevance ceiling=%.3f over %d; Plan 01 top1 thresholds (>=0.80 and >=0.10 over raw trending) met=%t",
		totals.ranker.top1/n, totals.scenarios,
		float64(totals.rankerFeasibleTop1)/feasible, totals.feasibleScenarios,
		float64(totals.feasibleRelevant)/n, totals.scenarios,
		totals.ranker.top1/n >= 0.80 && (totals.ranker.top1-totals.trending.top1)/n >= 0.10)
	if coldStart.scenarios > 0 {
		coldN := float64(coldStart.scenarios)
		t.Logf("cold-start (no taste signals): scenarios=%d; top1/NDCG@5 raw trending=%.3f/%.3f, ranker=%.3f/%.3f; abstentions=%d/%d expected, %d/%d predicted; abstentions count as zero top1 and NDCG in these unconditional rates",
			coldStart.scenarios,
			coldStart.trending.top1/coldN, coldStart.trending.ndcg/coldN,
			coldStart.ranker.top1/coldN, coldStart.ranker.ndcg/coldN,
			coldStart.expectedAbstentions, coldStart.scenarios,
			coldStart.predictedAbstentions, coldStart.scenarios)
	}
}

type evaluationMetricsV2 struct{ top1, ndcg float64 }

type evaluationTotalsV2 struct {
	scenarios, feasibleScenarios, feasibleRelevant, coveredScenarios            int
	emptyResults, expectedAbstentions, predictedAbstentions, correctAbstentions int
	trendingViolations, filteredTrendingViolations, rankerViolations            int
	trendingCandidates, filteredTrendingCandidates, rankerCandidates            int
	rankerFeasibleTop1                                                          int
	trending, filteredTrending, ranker                                          evaluationMetricsV2
}

func (totals *evaluationTotalsV2) add(metrics evaluationTotalsV2) {
	totals.scenarios++
	totals.feasibleScenarios += metrics.feasibleScenarios
	totals.feasibleRelevant += metrics.feasibleRelevant
	totals.coveredScenarios += metrics.coveredScenarios
	totals.emptyResults += metrics.emptyResults
	totals.expectedAbstentions += metrics.expectedAbstentions
	totals.predictedAbstentions += metrics.predictedAbstentions
	totals.correctAbstentions += metrics.correctAbstentions
	totals.trendingViolations += metrics.trendingViolations
	totals.filteredTrendingViolations += metrics.filteredTrendingViolations
	totals.rankerViolations += metrics.rankerViolations
	totals.trendingCandidates += metrics.trendingCandidates
	totals.filteredTrendingCandidates += metrics.filteredTrendingCandidates
	totals.rankerCandidates += metrics.rankerCandidates
	totals.rankerFeasibleTop1 += metrics.rankerFeasibleTop1
	totals.trending.top1 += metrics.trending.top1
	totals.trending.ndcg += metrics.trending.ndcg
	totals.filteredTrending.top1 += metrics.filteredTrending.top1
	totals.filteredTrending.ndcg += metrics.filteredTrending.ndcg
	totals.ranker.top1 += metrics.ranker.top1
	totals.ranker.ndcg += metrics.ranker.ndcg
}

func evaluateScenarioV2(t *testing.T, scenario evaluationScenarioV2, allowFeasibleNoRelevant bool) evaluationTotalsV2 {
	t.Helper()
	if scenario.ID == "" || scenario.ViewerBrief == "" || scenario.MediaType == "" || scenario.Constraints.MediaType != scenario.MediaType || len(scenario.Candidates) != 20 {
		t.Fatalf("%s has incomplete scenario metadata or candidate count", scenario.ID)
	}
	bySIMKLID := make(map[string]evaluationCandidateV2, len(scenario.Candidates))
	byID := make(map[string]evaluationCandidateV2, len(scenario.Candidates))
	items := make([]discoveryItem, recommendationLimit)
	facts := make(map[string]verifiedCandidateFacts, len(scenario.Candidates))
	orderedCandidates := append([]evaluationCandidateV2(nil), scenario.Candidates...)
	for _, candidate := range scenario.Candidates {
		if candidate.ID == "" || candidate.SIMKLID == "" || candidate.Type != scenario.MediaType || candidate.Title == "" || candidate.Position < 0 || candidate.Position >= len(scenario.Candidates) {
			t.Fatalf("%s has invalid candidate identity/type/title/position: %+v", scenario.ID, candidate)
		}
		if _, err := strconv.ParseUint(candidate.SIMKLID, 10, 64); err != nil {
			t.Fatalf("%s candidate %q has non-numeric SIMKL ID", scenario.ID, candidate.SIMKLID)
		}
		if _, exists := bySIMKLID[candidate.SIMKLID]; exists {
			t.Fatalf("%s repeats SIMKL ID %q", scenario.ID, candidate.SIMKLID)
		}
		bySIMKLID[candidate.SIMKLID] = candidate
		byID[candidate.ID] = candidate
		facts[candidate.Type+":"+candidate.ID] = verifiedCandidateFacts{RuntimeMinutes: candidate.Runtime, Genres: candidate.Genres}
	}
	sort.Slice(orderedCandidates, func(i, j int) bool {
		return orderedCandidates[i].Position < orderedCandidates[j].Position
	})
	measuredGrades := make(map[string]int, recommendationLimit)
	for position, candidate := range orderedCandidates {
		if candidate.Position != position {
			t.Fatalf("%s has missing trending position %d", scenario.ID, position)
		}
		if position < recommendationLimit {
			items[position] = discoveryItem{ID: candidate.ID, Type: candidate.Type, Title: candidate.Title}
		}
	}

	grades := make(map[string]int, len(scenario.Judgments))
	for _, judgment := range scenario.Judgments {
		if _, exists := bySIMKLID[judgment.SIMKLID]; !exists || judgment.Grade < 0 || judgment.Grade > 3 || strings.TrimSpace(judgment.Rationale) == "" {
			t.Fatalf("%s has invalid judgment: %+v", scenario.ID, judgment)
		}
		if _, exists := grades[judgment.SIMKLID]; exists {
			t.Fatalf("%s repeats judgment for SIMKL ID %q", scenario.ID, judgment.SIMKLID)
		}
		grades[bySIMKLID[judgment.SIMKLID].ID] = judgment.Grade
	}
	if len(grades) == 0 && !scenario.Abstention.Expected && !allowFeasibleNoRelevant {
		t.Fatalf("%s has no independent judgments", scenario.ID)
	}
	for _, item := range items {
		measuredGrades[item.ID] = grades[item.ID]
	}

	constraints := rankingConstraints{MediaType: scenario.Constraints.MediaType, MaxRuntime: scenario.Constraints.MaxRuntime}
	if scenario.Constraints.Genre != nil {
		constraints.RequiredGenre = *scenario.Constraints.Genre
	}
	for simklID, grade := range grades {
		if grade > 0 && !meetsEvaluationConstraints(byID[simklID].toEvaluationCandidate(), scenario.Constraints) {
			t.Fatalf("%s labels infeasible candidate %q as relevant", scenario.ID, simklID)
		}
	}
	taste := make([]tasteSignal, len(scenario.Taste))
	for i, signal := range scenario.Taste {
		if signal.Kind != "genre" || strings.TrimSpace(signal.Value) == "" || signal.Weight <= 0 || signal.Weight > 1 || math.IsNaN(signal.Weight) || math.IsInf(signal.Weight, 0) {
			t.Fatalf("%s has invalid taste evidence: %+v", scenario.ID, signal)
		}
		taste[i] = tasteSignal(signal)
	}

	first12Feasible := false
	first12Relevant := false
	for _, item := range items {
		candidate := byID[item.ID]
		feasible := meetsEvaluationConstraints(candidate.toEvaluationCandidate(), scenario.Constraints)
		if feasible {
			first12Feasible = true
			if grades[candidate.ID] > 0 {
				first12Relevant = true
			}
		}
	}
	if scenario.NoMatch != !first12Feasible || scenario.Abstention.Expected != !first12Feasible || (scenario.Abstention.Expected && strings.TrimSpace(scenario.Abstention.Reason) == "") {
		t.Fatalf("%s abstention labels disagree with first-12 feasibility: expected=%t feasible=%t reason=%q", scenario.ID, scenario.Abstention.Expected, first12Feasible, scenario.Abstention.Reason)
	}

	trendingOrder := ids(items)
	filteredOrder := make([]string, 0, recommendationLimit)
	trendingViolations, filteredViolations := 0, 0
	for _, item := range items {
		candidate := byID[item.ID]
		if meetsEvaluationConstraints(candidate.toEvaluationCandidate(), scenario.Constraints) {
			filteredOrder = append(filteredOrder, item.ID)
		} else {
			trendingViolations++
		}
	}
	base := evaluateGradedOrder(trendingOrder, measuredGrades)
	filtered := evaluateGradedOrder(filteredOrder, measuredGrades)
	ranked := rankCandidates(rankingRequest{Candidates: items, Facts: facts, Constraints: constraints, Taste: taste})
	again := rankCandidates(rankingRequest{Candidates: items, Facts: facts, Constraints: constraints, Taste: taste})
	if len(ranked) != len(again) {
		t.Fatalf("%s ranker is not deterministic", scenario.ID)
	}
	rankedIDs := make([]string, len(ranked))
	rankerViolations := 0
	for i, candidate := range ranked {
		rankedIDs[i] = candidate.Item.ID
		if candidate.Item != again[i].Item || candidate.Score != again[i].Score {
			t.Fatalf("%s ranker changed on replay", scenario.ID)
		}
		if !meetsEvaluationConstraints(byID[candidate.Item.ID].toEvaluationCandidate(), scenario.Constraints) {
			rankerViolations++
		}
	}
	rankerMetrics := evaluateGradedOrder(rankedIDs, measuredGrades)
	if rankerViolations != 0 {
		t.Fatalf("%s ranker returned %d hard-constraint violations", scenario.ID, rankerViolations)
	}
	predictedAbstain := len(rankedIDs) == 0
	metrics := evaluationTotalsV2{
		trending: base, filteredTrending: filtered, ranker: rankerMetrics,
		trendingViolations: trendingViolations, filteredTrendingViolations: filteredViolations, rankerViolations: rankerViolations,
		trendingCandidates: len(trendingOrder), filteredTrendingCandidates: len(filteredOrder), rankerCandidates: len(rankedIDs),
	}
	if first12Feasible {
		metrics.feasibleScenarios = 1
		if first12Relevant {
			metrics.feasibleRelevant = 1
			if len(rankedIDs) > 0 && grades[rankedIDs[0]] > 0 {
				metrics.rankerFeasibleTop1 = 1
			}
		}
	}
	if first12Relevant {
		metrics.coveredScenarios = 1
	}
	if predictedAbstain {
		metrics.emptyResults = 1
		metrics.predictedAbstentions = 1
	}
	if scenario.Abstention.Expected {
		metrics.expectedAbstentions = 1
	}
	if predictedAbstain == scenario.Abstention.Expected {
		metrics.correctAbstentions = 1
	}
	return metrics
}

func (candidate evaluationCandidateV2) toEvaluationCandidate() evaluationCandidate {
	return evaluationCandidate{
		ID: candidate.ID, Type: candidate.Type, Title: candidate.Title,
		Runtime: candidate.Runtime, Genres: candidate.Genres, Position: candidate.Position,
	}
}

func evaluateGradedOrder(order []string, grades map[string]int) evaluationMetricsV2 {
	var metrics evaluationMetricsV2
	if len(order) > 0 && grades[order[0]] > 0 {
		metrics.top1 = 1
	}
	for index, id := range order {
		if index == 5 {
			break
		}
		grade := grades[id]
		if grade > 0 {
			metrics.ndcg += (math.Pow(2, float64(grade)) - 1) / math.Log2(float64(index+2))
		}
	}
	idealGrades := make([]int, 0, len(grades))
	for _, grade := range grades {
		if grade > 0 {
			idealGrades = append(idealGrades, grade)
		}
	}
	sort.Slice(idealGrades, func(i, j int) bool { return idealGrades[i] > idealGrades[j] })
	ideal := 0.0
	for index, grade := range idealGrades {
		if index == 5 {
			break
		}
		ideal += (math.Pow(2, float64(grade)) - 1) / math.Log2(float64(index+2))
	}
	if ideal > 0 {
		metrics.ndcg /= ideal
	}
	return metrics
}
