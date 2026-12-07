package auth

import (
	"sync"
	"time"
)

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
	Surface                  string
	Cohort                   string
	SuccessfulResponses      uint64
	ShownOutputs             uint64
	EmptyOutputs             uint64
	PreferenceRetrievals     uint64
	EnabledEmptyRetrievals   uint64
	TasteReasonLike          uint64
	TasteReasonAvoid         uint64
	TonightRequests          uint64
	TonightSuccess           uint64
	TonightNoFit             uint64
	TonightDisabled          uint64
	TonightMisconfigured     uint64
	TonightUnavailable       uint64
	TonightTimeout           uint64
	TonightCanceled          uint64
	TonightInProgress        uint64
	TonightOther             uint64
	TonightSelectorCalls     uint64
	TonightFreshImpressions  uint64
	TonightReplays           uint64
	TonightUsageKnownCalls   uint64
	TonightUsageUnknownCalls uint64
	TonightInputTokens       uint64
	TonightOutputTokens      uint64
	// Fixed buckets: <=100ms, <=250ms, <=500ms, <=1s, <=2s, <=4s, <=8s, >8s.
	TonightLatencyBuckets [8]uint64
}

// RecommendationTelemetry is deliberately process-local and bounded to three
// fixed cohorts and one measured surface.
type RecommendationTelemetry struct {
	mu       sync.Mutex
	counts   [3]RecommendationTelemetrySnapshot
	tTonight RecommendationTelemetrySnapshot
}

const telemetryCounterCap uint64 = 1_000_000_000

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
	counts.SuccessfulResponses = telemetryAdd(counts.SuccessfulResponses, 1)
	counts.PreferenceRetrievals = telemetryAdd(counts.PreferenceRetrievals, uint64(retrieved))
	if memoryEnabled && retrieved == 0 {
		counts.EnabledEmptyRetrievals = telemetryAdd(counts.EnabledEmptyRetrievals, 1)
	}
	if len(response.Items) == 0 {
		counts.EmptyOutputs = telemetryAdd(counts.EmptyOutputs, 1)
	} else {
		counts.ShownOutputs = telemetryAdd(counts.ShownOutputs, 1)
	}
	for _, item := range response.Items {
		switch item.ReasonKey {
		case "taste.preference.like":
			counts.TasteReasonLike = telemetryAdd(counts.TasteReasonLike, 1)
		case "taste.preference.avoid":
			counts.TasteReasonAvoid = telemetryAdd(counts.TasteReasonAvoid, 1)
		}
	}
}

// recordTonightAIRequest stores fixed process-local aggregates. It accepts no
// request or user data, keeping identifiers, prompts, and titles out of telemetry.
func (t *RecommendationTelemetry) recordTonightAIRequest(status string, elapsed time.Duration, selectorCalls int, usageKnown bool, inputTokens, outputTokens int, impressionCommitted, replay bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	c := &t.tTonight
	c.TonightRequests = telemetryAdd(c.TonightRequests, 1)
	switch status {
	case "success":
		c.TonightSuccess = telemetryAdd(c.TonightSuccess, 1)
	case "no_fit":
		c.TonightNoFit = telemetryAdd(c.TonightNoFit, 1)
	case "disabled":
		c.TonightDisabled = telemetryAdd(c.TonightDisabled, 1)
	case "misconfigured":
		c.TonightMisconfigured = telemetryAdd(c.TonightMisconfigured, 1)
	case "provider_unavailable", "unavailable":
		c.TonightUnavailable = telemetryAdd(c.TonightUnavailable, 1)
	case "timeout":
		c.TonightTimeout = telemetryAdd(c.TonightTimeout, 1)
	case "canceled":
		c.TonightCanceled = telemetryAdd(c.TonightCanceled, 1)
	case "in_progress":
		c.TonightInProgress = telemetryAdd(c.TonightInProgress, 1)
	default:
		c.TonightOther = telemetryAdd(c.TonightOther, 1)
	}
	if selectorCalls > 0 {
		c.TonightSelectorCalls = telemetryAdd(c.TonightSelectorCalls, uint64(selectorCalls))
		if usageKnown {
			c.TonightUsageKnownCalls = telemetryAdd(c.TonightUsageKnownCalls, uint64(selectorCalls))
			c.TonightInputTokens = telemetryAdd(c.TonightInputTokens, telemetryNonnegative(inputTokens))
			c.TonightOutputTokens = telemetryAdd(c.TonightOutputTokens, telemetryNonnegative(outputTokens))
		} else {
			c.TonightUsageUnknownCalls = telemetryAdd(c.TonightUsageUnknownCalls, uint64(selectorCalls))
		}
	}
	if impressionCommitted {
		c.TonightFreshImpressions = telemetryAdd(c.TonightFreshImpressions, 1)
	}
	if replay {
		c.TonightReplays = telemetryAdd(c.TonightReplays, 1)
	}
	index := tonightLatencyBucket(elapsed)
	c.TonightLatencyBuckets[index] = telemetryAdd(c.TonightLatencyBuckets[index], 1)
}

func telemetryAdd(current, amount uint64) uint64 {
	if amount >= telemetryCounterCap-current {
		return telemetryCounterCap
	}
	return current + amount
}

func telemetryNonnegative(value int) uint64 {
	if value < 0 {
		return 0
	}
	if uint64(value) > telemetryCounterCap {
		return telemetryCounterCap
	}
	return uint64(value)
}

func tonightLatencyBucket(elapsed time.Duration) int {
	switch {
	case elapsed <= 100*time.Millisecond:
		return 0
	case elapsed <= 250*time.Millisecond:
		return 1
	case elapsed <= 500*time.Millisecond:
		return 2
	case elapsed <= time.Second:
		return 3
	case elapsed <= 2*time.Second:
		return 4
	case elapsed <= 4*time.Second:
		return 5
	case elapsed <= 8*time.Second:
		return 6
	default:
		return 7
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
	if t.tTonight.TonightRequests > 0 {
		t.tTonight.Surface = "TonightAI"
		t.tTonight.Cohort = "all"
		rows = append(rows, t.tTonight)
		t.tTonight = RecommendationTelemetrySnapshot{}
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
