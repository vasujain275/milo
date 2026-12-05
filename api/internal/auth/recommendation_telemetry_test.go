package auth

import (
	"encoding/json"
	"strings"
	"testing"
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
