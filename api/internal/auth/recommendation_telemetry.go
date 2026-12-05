package auth

import "sync"

const (
	recommendationSurfaceRecommendations = "Recommendations"
	RecommendationCohortLegacy           = "legacy_unobserved"
	RecommendationCohortMemoryOff        = "shared_memory_off"
	RecommendationCohortMemoryOn         = "shared_memory_on"
)

// RecommendationCohort classifies only the observed ranker and Taste Memory
// consent state. Plan 03 impression and Plan 04 outcome aggregates should use
// the same fixed labels; legacy requests have no observed consent state.
func RecommendationCohort(rankerEnabled, tasteMemoryEnabled bool) string {
	if !rankerEnabled {
		return RecommendationCohortLegacy
	}
	if tasteMemoryEnabled {
		return RecommendationCohortMemoryOn
	}
	return RecommendationCohortMemoryOff
}

// RecommendationTelemetrySnapshot contains process-local aggregates only.
// Keep fields fixed and never add account, candidate, or evidence identifiers.
type RecommendationTelemetrySnapshot struct {
	Surface                string
	Cohort                 string
	SuccessfulResponses    uint64
	ShownOutputs           uint64
	EmptyOutputs           uint64
	PreferenceRetrievals   uint64
	EnabledEmptyRetrievals uint64
	TasteReasonLike        uint64
	TasteReasonAvoid       uint64
}

// RecommendationTelemetry is deliberately process-local and bounded to three
// fixed cohorts and one measured surface.
type RecommendationTelemetry struct {
	mu     sync.Mutex
	counts [3]RecommendationTelemetrySnapshot
}

func (t *RecommendationTelemetry) recordRecommendations(cohort string, memoryEnabled bool, retrieved int, response recommendationsResponse) {
	if retrieved < 0 {
		return
	}
	index := recommendationTelemetryCohortIndex(cohort)
	if index < 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	counts := &t.counts[index]
	counts.SuccessfulResponses++
	counts.PreferenceRetrievals += uint64(retrieved)
	if memoryEnabled && retrieved == 0 {
		counts.EnabledEmptyRetrievals++
	}
	if len(response.Items) == 0 {
		counts.EmptyOutputs++
	} else {
		counts.ShownOutputs++
	}
	for _, item := range response.Items {
		switch item.ReasonKey {
		case "taste.preference.like":
			counts.TasteReasonLike++
		case "taste.preference.avoid":
			counts.TasteReasonAvoid++
		}
	}
}

// Drain returns one fixed row per cohort and resets interval counters.
func (t *RecommendationTelemetry) Drain() []RecommendationTelemetrySnapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	cohorts := [...]string{RecommendationCohortLegacy, RecommendationCohortMemoryOff, RecommendationCohortMemoryOn}
	rows := make([]RecommendationTelemetrySnapshot, 0, len(cohorts))
	for i, cohort := range cohorts {
		counts := t.counts[i]
		if counts.SuccessfulResponses == 0 {
			continue
		}
		counts.Surface = recommendationSurfaceRecommendations
		counts.Cohort = cohort
		rows = append(rows, counts)
		t.counts[i] = RecommendationTelemetrySnapshot{}
	}
	return rows
}

func recommendationTelemetryCohortIndex(cohort string) int {
	switch cohort {
	case RecommendationCohortLegacy:
		return 0
	case RecommendationCohortMemoryOff:
		return 1
	case RecommendationCohortMemoryOn:
		return 2
	default:
		return -1
	}
}
