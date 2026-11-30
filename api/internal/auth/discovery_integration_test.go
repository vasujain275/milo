//go:build integration

package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDiscoveryPostgresCacheAndStaleFallback(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	providerFixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, providerFixture, 861)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }
	lastModified := "Mon, 30 Nov 2026 00:00:00 GMT"
	var calls atomic.Int32
	var failed bool
	body := discoveryFixtureBody(t)
	feed := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/discover/trending/today_100.json" || r.Header.Get("Authorization") != "" || r.Header.Get("simkl-api-key") != "" {
			t.Errorf("feed request leaked credentials or used wrong path: path=%s headers=%v", r.URL.Path, r.Header)
		}
		if failed {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		if r.Header.Get("If-Modified-Since") == lastModified {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Last-Modified", lastModified)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	defer feed.Close()
	h.discovery.client = feed.Client()
	h.discovery.feedURL = feed.URL + "/discover/trending/today_100.json"

	first := discoveryRequest(h, tokens[861])
	var got discoveryResponse
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &got) != nil || got.Source != "SIMKL" || got.Stale || got.UpdatedAt.Format(time.RFC3339) != "2026-11-30T00:00:00Z" || len(got.Sections) != 3 {
		t.Fatalf("initial discovery = %d %s (%#v)", first.Code, first.Body.String(), got)
	}
	if len(got.Sections[0].Items) != 12 || got.Sections[1].Type != "show" || got.Sections[2].Type != "anime" || got.Sections[0].Items[0].Poster != nil {
		t.Fatalf("bounded normalized feed = %#v", got.Sections)
	}
	if calls.Load() != 1 {
		t.Fatalf("initial upstream call count = %d", calls.Load())
	}
	if cached := discoveryRequest(h, tokens[861]); cached.Code != http.StatusOK || calls.Load() != 1 {
		t.Fatalf("fresh cache request = %d calls=%d body=%s", cached.Code, calls.Load(), cached.Body.String())
	}

	now = now.Add(discoveryFreshFor + time.Second)
	unchanged := discoveryRequest(h, tokens[861])
	if unchanged.Code != http.StatusOK || calls.Load() != 2 || !strings.Contains(unchanged.Body.String(), `"stale":false`) {
		t.Fatalf("conditional 304 refresh = %d calls=%d body=%s", unchanged.Code, calls.Load(), unchanged.Body.String())
	}
	failed = true
	now = now.Add(discoveryFreshFor + time.Second)
	stale := discoveryRequest(h, tokens[861])
	if stale.Code != http.StatusOK || calls.Load() != 3 || !strings.Contains(stale.Body.String(), `"stale":true`) || !strings.Contains(stale.Body.String(), `"id":"1"`) {
		t.Fatalf("stale fallback = %d calls=%d body=%s", stale.Code, calls.Load(), stale.Body.String())
	}
	if blocked := discoveryRequest(h, tokens[861]); blocked.Code != http.StatusOK || calls.Load() != 3 {
		t.Fatalf("failure cooldown made another feed request: %d calls=%d", blocked.Code, calls.Load())
	}
}

func TestDiscoveryPostgresInitialUnavailableAndAuth(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	providerFixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, providerFixture, 862)
	feed := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer feed.Close()
	h.discovery.client = feed.Client()
	h.discovery.feedURL = feed.URL + "/discover/trending/today_100.json"
	if invalid := discoveryRequest(h, "invalid-token"); invalid.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated discovery = %d %s", invalid.Code, invalid.Body.String())
	}
	if unavailable := discoveryRequest(h, tokens[862]); unavailable.Code != http.StatusServiceUnavailable || !strings.Contains(unavailable.Body.String(), "discovery_unavailable") {
		t.Fatalf("initial unavailable discovery = %d %s", unavailable.Code, unavailable.Body.String())
	}
}

func discoveryFixtureBody(t *testing.T) []byte {
	t.Helper()
	rows := make([]map[string]any, 15)
	for i := range rows {
		id := i + 1
		rows[i] = map[string]any{"title": "Movie", "year": 2024, "url": "/movies/" + strconv.Itoa(id) + "/movie", "ids": map[string]any{"simkl_id": id}}
	}
	body, err := json.Marshal(map[string]any{"movies": rows, "tv": []any{}, "anime": []any{}})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func discoveryRequest(h *Handler, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/discovery", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.Discovery(w, r)
	return w
}
