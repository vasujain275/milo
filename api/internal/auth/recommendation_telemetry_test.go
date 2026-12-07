package auth

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestRecommendationCohortUsesFixedConsentClasses(t *testing.T) {
	cases := []struct {
		name          string
		rankerEnabled bool
		memoryEnabled bool
		want          string
	}{
		{name: "legacy consent unobserved", rankerEnabled: false, memoryEnabled: false, want: RecommendationCohortLegacy},
		{name: "ranker with memory off", rankerEnabled: true, memoryEnabled: false, want: RecommendationCohortMemoryOff},
		{name: "ranker with memory on", rankerEnabled: true, memoryEnabled: true, want: RecommendationCohortMemoryOn},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := RecommendationCohort(tc.rankerEnabled, tc.memoryEnabled); got != tc.want {
				t.Fatalf("RecommendationCohort() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRecommendationTelemetryAggregatesFixedCountersAndDrains(t *testing.T) {
	telemetry := &RecommendationTelemetry{}
	response := recommendationsResponse{Items: []recommendationItem{
		{discoveryItem: discoveryItem{ID: "private-title-id", Title: "Private title"}, ReasonKey: "taste.preference.like", EvidenceIDs: []string{"private-preference-id"}},
		{discoveryItem: discoveryItem{ID: "other-title-id", Title: "Other title"}, ReasonKey: "taste.preference.avoid"},
		{ReasonKey: "arbitrary-unbounded-value"},
	}}
	telemetry.recordRecommendations(RecommendationCohortMemoryOn, true, 2, response)
	telemetry.recordRecommendations(RecommendationCohortMemoryOn, true, 0, recommendationsResponse{})
	telemetry.recordRecommendations(RecommendationCohortMemoryOff, false, 0, response)
	telemetry.recordRecommendations(RecommendationCohortLegacy, false, 0, recommendationsResponse{})
	telemetry.recordRecommendations("unbounded-account-or-cohort", false, 100, response)

	rows := telemetry.Drain()
	if len(rows) != 3 {
		t.Fatalf("Drain() returned %d rows, want 3 fixed cohort rows: %#v", len(rows), rows)
	}
	if rows[0].Cohort != RecommendationCohortLegacy || rows[1].Cohort != RecommendationCohortMemoryOff || rows[2].Cohort != RecommendationCohortMemoryOn {
		t.Fatalf("Drain() cohort order = %#v", rows)
	}
	if got := rows[0]; got.Surface != "Recommendations" || got.SuccessfulResponses != 1 || got.EmptyOutputs != 1 {
		t.Fatalf("legacy aggregate = %#v", got)
	}
	if got := rows[1]; got.SuccessfulResponses != 1 || got.ShownOutputs != 1 || got.EmptyOutputs != 0 || got.PreferenceRetrievals != 0 {
		t.Fatalf("memory-off aggregate = %#v", got)
	}
	if got := rows[2]; got.SuccessfulResponses != 2 || got.ShownOutputs != 1 || got.EmptyOutputs != 1 || got.PreferenceRetrievals != 2 || got.EnabledEmptyRetrievals != 1 || got.TasteReasonLike != 1 || got.TasteReasonAvoid != 1 {
		t.Fatalf("memory-on aggregate = %#v", got)
	}

	encoded, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	for _, privateValue := range []string{"private-title-id", "Private title", "other-title-id", "Other title", "private-preference-id", "unbounded-account-or-cohort", "arbitrary-unbounded-value"} {
		if strings.Contains(string(encoded), privateValue) {
			t.Fatalf("aggregate exposed private or unbounded value %q: %s", privateValue, encoded)
		}
	}
	if second := telemetry.Drain(); len(second) != 0 {
		t.Fatalf("second Drain() returned stale counters: %#v", second)
	}
}

func TestRecommendationTelemetryCountsEmptyEnabledRetrieval(t *testing.T) {
	telemetry := &RecommendationTelemetry{}
	telemetry.recordRecommendations(RecommendationCohortMemoryOn, true, 0, recommendationsResponse{Items: []recommendationItem{{ReasonKey: "taste.preference.like"}}})
	rows := telemetry.Drain()
	if len(rows) != 1 || rows[0].SuccessfulResponses != 1 || rows[0].ShownOutputs != 1 || rows[0].PreferenceRetrievals != 0 || rows[0].EnabledEmptyRetrievals != 1 {
		t.Fatalf("enabled empty retrieval aggregate = %#v", rows)
	}
}

func TestTonightAITelemetryAggregatesFixedStatusesUsageAndReplay(t *testing.T) {
	telemetry := &RecommendationTelemetry{}
	// These represent success, a deterministic no-fit before the model, an
	// idempotent receipt replay, a provider failure, and cancellation before the
	// selector node. Only the first actually committed an impression.
	telemetry.recordTonightAIRequest("success", 150*time.Millisecond, 1, true, 0, 0, true, false)
	telemetry.recordTonightAIRequest("success", 220*time.Millisecond, 1, true, 10, 20, true, false)
	telemetry.recordTonightAIRequest("no_fit", 25*time.Millisecond, 0, false, 0, 0, false, false)
	telemetry.recordTonightAIRequest("success", 20*time.Millisecond, 0, false, 0, 0, false, true)
	telemetry.recordTonightAIRequest("provider_unavailable", 900*time.Millisecond, 1, false, 0, 0, false, false)
	telemetry.recordTonightAIRequest("canceled", 0, 0, false, 0, 0, false, false)
	telemetry.recordTonightAIRequest("disabled", 15*time.Millisecond, 0, false, 0, 0, false, false)
	telemetry.recordTonightAIRequest("misconfigured", 30*time.Millisecond, 0, false, 0, 0, false, false)

	rows := telemetry.Drain()
	if len(rows) != 1 {
		t.Fatalf("Drain() returned %d rows, want one Tonight aggregate: %#v", len(rows), rows)
	}
	got := rows[0]
	if got.Surface != "TonightAI" || got.Cohort != "all" || got.TonightRequests != 8 || got.TonightSuccess != 3 || got.TonightNoFit != 1 || got.TonightUnavailable != 1 || got.TonightCanceled != 1 || got.TonightDisabled != 1 || got.TonightMisconfigured != 1 {
		t.Fatalf("Tonight status aggregates = %#v", got)
	}
	if got.TonightSelectorCalls != 3 || got.TonightUsageKnownCalls != 2 || got.TonightUsageUnknownCalls != 1 || got.TonightInputTokens != 10 || got.TonightOutputTokens != 20 {
		t.Fatalf("Tonight call/usage aggregates = %#v", got)
	}
	if got.TonightFreshImpressions != 2 || got.TonightReplays != 1 {
		t.Fatalf("Tonight impression/replay aggregates = %#v", got)
	}
	if got.TonightLatencyBuckets[0] != 5 || got.TonightLatencyBuckets[1] != 2 || got.TonightLatencyBuckets[3] != 1 {
		t.Fatalf("Tonight latency histogram = %#v", got.TonightLatencyBuckets)
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	for _, privateValue := range []string{"account-123", "title-456", "prompt text", "candidate-789"} {
		if strings.Contains(string(encoded), privateValue) {
			t.Fatalf("Tonight aggregate exposed %q: %s", privateValue, encoded)
		}
	}
	if second := telemetry.Drain(); len(second) != 0 {
		t.Fatalf("second Drain() returned stale Tonight counters: %#v", second)
	}
}

func TestTonightAITelemetryCapsTotalsAndUnknownStatuses(t *testing.T) {
	telemetry := &RecommendationTelemetry{}
	telemetry.tTonight.TonightRequests = telemetryCounterCap
	telemetry.recordTonightAIRequest("unexpected-private-status", time.Hour, 0, false, 0, 0, false, false)
	rows := telemetry.Drain()
	if len(rows) != 1 || rows[0].TonightRequests != telemetryCounterCap || rows[0].TonightOther != 1 || rows[0].TonightLatencyBuckets[7] != 1 {
		t.Fatalf("capped unknown status aggregate = %#v", rows)
	}
}
