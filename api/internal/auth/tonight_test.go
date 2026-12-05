package auth

import (
	"crypto/hmac"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const validTonightRequest = `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd"}`

func TestDecodeTonightRequestValidatesBoundsAndNulls(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{name: "valid", body: validTonightRequest, want: true},
		{name: "explicit null", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","constraints":{"mood":null}}`},
		{name: "unknown field", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","other":true}`},
		{name: "empty media types", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","media_types":[]}`},
		{name: "duplicate media type", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","media_types":["movie","movie"]}`},
		{name: "unsupported content limit", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","constraints":{"content_limits":["rating"]}}`},
		{name: "viewer count without together", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","constraints":{"viewer_count":2}}`},
		{name: "invalid episode count type", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","media_types":["movie"],"constraints":{"episode_count":1}}`},
		{name: "clear on initial request", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","clear_constraints":["available_minutes"]}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", strings.NewReader(test.body))
			_, err := decodeTonightRequest(httptest.NewRecorder(), r)
			if (err == nil) != test.want {
				t.Fatalf("decodeTonightRequest() error = %v, want success %v", err, test.want)
			}
		})
	}
}

func TestRankTonightEnforcesVerifiedRuntimeAndUnsupportedHardFacts(t *testing.T) {
	minutes := 90
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	tooLong, short := 120, 80
	genres := []string{"Fantasy"}
	discovery := discoveryResponse{
		Source: "SIMKL", UpdatedAt: now,
		Sections: []discoverySection{{Type: "movie", Items: []discoveryItem{
			{ID: "100", Type: "movie", Title: "Long", URL: "https://simkl.com/movies/100/long", runtimeMinutes: &tooLong},
			{ID: "101", Type: "movie", Title: "Short", URL: "https://simkl.com/movies/101/short", runtimeMinutes: &short, genres: &genres},
		}}, {Type: "show", Items: []discoveryItem{{ID: "200", Type: "show", Title: "Series", URL: "https://simkl.com/tv/200/series"}}}},
	}
	req := tonightRequest{RequestID: "2d0a673e-e0bc-4a98-9b1e-1742346f16fd", Constraints: tonightConstraints{AvailableMinutes: &minutes}}
	got, ranked := rankTonight(discovery, nil, nil, true, req, nil)
	if got.Status != "ready" || len(ranked) != 1 || ranked[0].Item.ID != "101" {
		t.Fatalf("runtime-filtered result = status %q, ranked %#v", got.Status, ranked)
	}
	if got.Items[0].ConstraintMatch["available_minutes"] != "matched" {
		t.Fatalf("verified runtime match missing: %#v", got.Items[0].ConstraintMatch)
	}
	req.Constraints.ContentLimits = []string{"violence"}
	got, ranked = rankTonight(discovery, nil, nil, true, req, nil)
	if got.Status != "no_fit" || len(got.Items) != 0 || len(ranked) != 0 || !containsString(got.NoFitAxes, "content_limits") {
		t.Fatalf("unknown content ratings should fail closed: %#v, ranked %#v", got, ranked)
	}
	req.Constraints.ContentLimits = nil
	req.Constraints.EpisodeCount = intPointer(1)
	got, ranked = rankTonight(discovery, nil, nil, true, req, nil)
	if got.Status != "no_fit" || len(ranked) != 0 || !containsString(got.NoFitAxes, "episode_count") {
		t.Fatalf("episode count without verified episode runtime should not fit: %#v, ranked %#v", got, ranked)
	}
}

func intPointer(value int) *int { return &value }

func TestTonightRejectsUnsupportedMoodExplicitly(t *testing.T) {
	h := &Handler{}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/recommendations/tonight", strings.NewReader(`{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","constraints":{"mood":"light"}}`))
	w := httptest.NewRecorder()
	h.Tonight(w, r)
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), `"error":"mood_not_supported"`) {
		t.Fatalf("unsupported mood response = %d %s", w.Code, w.Body.String())
	}
}

func TestTonightFingerprintIsStableAndDomainSeparated(t *testing.T) {
	value := tonightRequest{RequestID: "2d0a673e-e0bc-4a98-9b1e-1742346f16fd"}
	first, err := tonightFingerprint(strings.Repeat("k", 32), "request", value)
	if err != nil {
		t.Fatal(err)
	}
	second, err := tonightFingerprint(strings.Repeat("k", 32), "request", value)
	if err != nil {
		t.Fatal(err)
	}
	taste, err := tonightFingerprint(strings.Repeat("k", 32), "taste", value)
	if err != nil {
		t.Fatal(err)
	}
	if !hmac.Equal(first, second) || hmac.Equal(first, taste) || len(first) != 32 {
		t.Fatalf("fingerprints not stable/domain-separated: first=%x second=%x taste=%x", first, second, taste)
	}
}
