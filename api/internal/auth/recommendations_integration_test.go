//go:build integration

package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRecommendationsPostgresAccountScopedRankingAndColdStart(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 871, 872, 873)
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	var feedCalls atomic.Int32
	feed := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		feedCalls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer feed.Close()
	sections := recommendationFixture().Sections
	h.discovery = newDiscoveryState()
	h.discovery.client = feed.Client()
	h.discovery.feedURL = feed.URL
	h.discovery.sections = sections
	h.discovery.updatedAt = now.Add(-time.Hour)
	h.discovery.fetchedAt = now
	h.discovery.hasSnapshot = true

	if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at,last_attempt_at) VALUES(871,$1,$2),(872,$3,$3)`, now.Add(-2*time.Hour), now.Add(-time.Hour), now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status) VALUES
		(871,'show',87101,'Watched show','watching'),
		(871,'show',87102,'Finished show','completed'),
		(871,'anime',87103,'Finished anime','completed'),
		(871,'movie',42,'Planned movie collision','plantowatch'),
		(872,'anime',87201,'Finished anime','completed'),
		(872,'anime',87202,'Watching anime','watching'),
		(872,'movie',87203,'Finished movie','completed'),
		(872,'show',42,'Dropped show collision','dropped'),
		(873,'show',42,'Dropped show collision','dropped')`); err != nil {
		t.Fatal(err)
	}

	var member, animeHeavy, cold recommendationsResponse
	if got := recommendationsRequest(h, tokens[871]); got.Code != http.StatusOK || json.Unmarshal(got.Body.Bytes(), &member) != nil {
		t.Fatalf("member recommendations = %d %s", got.Code, got.Body.String())
	}
	if got := recommendationsRequest(h, tokens[872]); got.Code != http.StatusOK || json.Unmarshal(got.Body.Bytes(), &animeHeavy) != nil {
		t.Fatalf("anime-heavy recommendations = %d %s", got.Code, got.Body.String())
	}
	if got := recommendationsRequest(h, tokens[873]); got.Code != http.StatusOK || json.Unmarshal(got.Body.Bytes(), &cold) != nil {
		t.Fatalf("cold-start recommendations = %d %s", got.Code, got.Body.String())
	}
	if member.Items[0].Type != "show" || member.Items[0].ID != "42" || !member.LibraryStale || member.LibraryUpdatedAt == nil || member.Stale {
		t.Fatalf("show-heavy account response = %#v", member)
	}
	if animeHeavy.Items[0].Type != "anime" || animeHeavy.Items[0].ID != "42" || animeHeavy.LibraryStale || animeHeavy.ColdStart {
		t.Fatalf("anime-heavy account response = %#v", animeHeavy)
	}
	if member.ColdStart || member.Items[0].Reason != "Based on 2 completed or currently watching show titles." {
		t.Fatalf("member grounded reason = %#v", member.Items[0])
	}
	if cold.LibraryUpdatedAt != nil || !cold.LibraryStale || !cold.ColdStart || cold.Items[0].Type != "movie" || cold.Items[1].Type != "show" || cold.Items[2].Type != "anime" {
		t.Fatalf("cold-start baseline = %#v", cold)
	}
	if cold.Items[0].ID != "42" || cold.Items[1].ID == "42" || cold.Items[2].ID != "42" {
		t.Fatalf("typed exclusions leaked across media types = %#v", cold.Items[:3])
	}
	for _, response := range []recommendationsResponse{member, animeHeavy, cold} {
		if len(response.Items) > recommendationLimit || response.Source != "SIMKL" || response.UpdatedAt.IsZero() {
			t.Fatalf("recommendation bounds/source = %#v", response)
		}
	}
	if feedCalls.Load() != 0 {
		t.Fatalf("fresh shared discovery cache made %d upstream requests", feedCalls.Load())
	}

	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}
	empty := recommendationsRequest(h, tokens[873])
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), `"items":[]`) {
		t.Fatalf("empty discovery candidates = %d %s", empty.Code, empty.Body.String())
	}

	h.discovery.hasSnapshot = false
	h.discovery.fetchedAt = time.Time{}
	h.discovery.retryAt = time.Time{}
	unavailable := recommendationsRequest(h, tokens[873])
	if unavailable.Code != http.StatusServiceUnavailable || !strings.Contains(unavailable.Body.String(), `"error":"recommendations_unavailable"`) {
		t.Fatalf("missing discovery feed = %d %s", unavailable.Code, unavailable.Body.String())
	}
	if feedCalls.Load() != 1 {
		t.Fatalf("missing-feed request count = %d, want 1", feedCalls.Load())
	}
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	for accountID, counts := range fixture.countsByAccount {
		if counts["all-items/shows"] != 0 || counts["all-items/movies"] != 0 || counts["all-items/anime"] != 0 {
			t.Fatalf("recommendations triggered library sync for account %d: %#v", accountID, counts)
		}
	}
}

func TestRecommendationsPostgresRankerFlagModes(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 879)
	rankedConfig := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32), RecommendationRankerEnabled: true}
	rankedHandler, rankedTokens := libraryTestHandlerWithConfig(t, db, fixture, rankedConfig, 881)
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	h.discovery = newDiscoveryState()
	h.discovery.hasSnapshot, h.discovery.updatedAt, h.discovery.fetchedAt = true, now, now
	h.discovery.sections = recommendationFixture().Sections
	rankedHandler.now = h.now
	rankedHandler.discovery = newDiscoveryState()
	rankedHandler.discovery.hasSnapshot, rankedHandler.discovery.updatedAt, rankedHandler.discovery.fetchedAt = true, now, now
	rankedHandler.discovery.sections = h.discovery.sections
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status) VALUES(879,'show',87901,'Watched show','watching'),(881,'show',88101,'Watched show','watching')`); err != nil {
		t.Fatal(err)
	}
	legacy := recommendationsRequest(h, tokens[879])
	ranked := recommendationsRequest(rankedHandler, rankedTokens[881])
	var legacyBody, rankedBody recommendationsResponse
	if legacy.Code != http.StatusOK || json.Unmarshal(legacy.Body.Bytes(), &legacyBody) != nil || ranked.Code != http.StatusOK || json.Unmarshal(ranked.Body.Bytes(), &rankedBody) != nil {
		t.Fatalf("legacy/ranked requests = %d %s / %d %s", legacy.Code, legacy.Body.String(), ranked.Code, ranked.Body.String())
	}
	if legacyBody.Items[0].Type != "show" || rankedBody.Items[0].Type != "show" || legacyBody.Items[0].Reason != rankedBody.Items[0].Reason {
		t.Fatalf("GET modes lost baseline order/evidence: legacy=%#v ranked=%#v", legacyBody.Items[0], rankedBody.Items[0])
	}
}

func recommendationsRequest(h *Handler, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/recommendations", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.Recommendations(w, r)
	return w
}
