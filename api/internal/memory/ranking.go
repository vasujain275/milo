package memory

import (
	"math"
	"time"
)

type DefaultMemoryRanker struct {
	Now func() time.Time
}

func (r DefaultMemoryRanker) RankFact(query string, fact Fact, distance *float64, now time.Time) RankedFact {
	if r.Now != nil {
		now = r.Now().UTC()
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	score := vectorSimilarityScore(distance) * 0.45
	reasons := []string{}
	if distance != nil {
		reasons = append(reasons, "vector_distance")
	}

	confBoost := scoreConfidenceImportance(fact.Confidence, fact.Importance)
	if confBoost > 0 {
		score += confBoost * 0.12
		reasons = append(reasons, "confidence_importance")
	}

	recency := recencyScore(now, fact.LastReinforcedAt)
	if recency > 0 {
		score += recency * 0.08
		reasons = append(reasons, "recency")
	}

	if boost := sourceBoost(fact.SourceType); boost > 0 {
		score += boost
		reasons = append(reasons, string(fact.SourceType))
	}

	if boost := categoryBoost(query, fact.Category); boost > 0 {
		score += boost
		reasons = append(reasons, "category_match")
	}

	if fact.Sensitivity == SensitivitySensitive {
		score -= 0.03
		reasons = append(reasons, "sensitivity")
	}

	return RankedFact{Fact: fact, Score: clamp01(score), Distance: distance, Reasons: reasons}
}

func (r DefaultMemoryRanker) RankSummary(query string, summary Summary, distance *float64, now time.Time) RankedSummary {
	if r.Now != nil {
		now = r.Now().UTC()
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	score := vectorSimilarityScore(distance) * 0.45
	reasons := []string{}
	if distance != nil {
		reasons = append(reasons, "vector_distance")
	}

	if overlap := overlapScore(query, summary.SummaryText); overlap > 0 {
		score += overlap * 0.15
		reasons = append(reasons, "text_overlap")
	}

	if summary.QualityScore > 0 {
		score += float64(summary.QualityScore) * 0.12
		reasons = append(reasons, "quality")
	}

	if recency := recencyScore(now, summary.RefreshedAtOrGeneratedAt()); recency > 0 {
		score += recency * 0.08
		reasons = append(reasons, "recency")
	}

	return RankedSummary{Summary: summary, Score: clamp01(score), Distance: distance, Reasons: reasons}
}

func clamp01(v float64) float64 {
	return math.Max(0, math.Min(1, v))
}

func (s Summary) RefreshedAtOrGeneratedAt() time.Time {
	if s.RefreshedAt != nil {
		return *s.RefreshedAt
	}
	return s.GeneratedAt
}
