//go:build integration

package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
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
		if response.ImpressionID == "" {
			t.Fatalf("keyless response has no impression id: %#v", response)
		}
		for _, item := range response.Items {
			if item.CandidateImpressionID == "" {
				t.Fatalf("keyless emitted card has no impression id: %#v", item)
			}
		}
	}
	if member.ImpressionID == animeHeavy.ImpressionID || animeHeavy.ImpressionID == cold.ImpressionID || member.ImpressionID == cold.ImpressionID {
		t.Fatalf("keyless requests reused an impression id: %q %q %q", member.ImpressionID, animeHeavy.ImpressionID, cold.ImpressionID)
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

func TestRecommendationsPostgresImpressionReplayAndAccountScope(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 884, 885)
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	h.discovery = newDiscoveryState()
	h.discovery.hasSnapshot = true
	h.discovery.updatedAt = now
	h.discovery.fetchedAt = now
	h.discovery.sections = recommendationFixture().Sections
	requestID := "ef798b2d-7e61-4ab2-a5c2-8fb49e188950"
	start := make(chan struct{})
	responses := make([]*httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for i := range responses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			responses[i] = recommendationsRequestWithID(h, tokens[884], requestID)
		}(i)
	}
	close(start)
	wg.Wait()
	first := responses[0]
	var original recommendationsResponse
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &original) != nil {
		t.Fatalf("first keyed response = %d %s", first.Code, first.Body.String())
	}
	if original.ImpressionID == "" || len(original.Items) == 0 {
		t.Fatalf("keyed response has no impression cards: %#v", original)
	}
	var concurrent recommendationsResponse
	if responses[1].Code != http.StatusOK || json.Unmarshal(responses[1].Body.Bytes(), &concurrent) != nil || concurrent.ImpressionID != original.ImpressionID {
		t.Fatalf("simultaneous keyed request did not replay the saved impression: %d %s", responses[1].Code, responses[1].Body.String())
	}
	if len(concurrent.Items) != len(original.Items) {
		t.Fatalf("simultaneous replay changed card count: %d != %d", len(concurrent.Items), len(original.Items))
	}
	for i := range original.Items {
		if concurrent.Items[i].CandidateImpressionID != original.Items[i].CandidateImpressionID {
			t.Fatalf("simultaneous replay changed card id at %d", i)
		}
	}
	for _, item := range original.Items {
		if item.CandidateImpressionID == "" {
			t.Fatalf("emitted card has no candidate impression id: %#v", item)
		}
	}
	h.discovery.hasSnapshot = false
	h.discovery.feedURL = ""
	replay := recommendationsRequestWithID(h, tokens[884], requestID)
	var repeated recommendationsResponse
	if replay.Code != http.StatusOK || json.Unmarshal(replay.Body.Bytes(), &repeated) != nil {
		t.Fatalf("keyed replay without feed = %d %s", replay.Code, replay.Body.String())
	}
	if original.ImpressionID != repeated.ImpressionID || len(original.Items) != len(repeated.Items) {
		t.Fatalf("replay changed impression/cards: first=%#v replay=%#v", original, repeated)
	}
	for i := range original.Items {
		if original.Items[i].CandidateImpressionID != repeated.Items[i].CandidateImpressionID {
			t.Fatalf("replay changed card id at %d: %q != %q", i, original.Items[i].CandidateImpressionID, repeated.Items[i].CandidateImpressionID)
		}
	}
	if _, err := db.Exec(`UPDATE public.simkl_tonight_impressions SET expires_at=now()-interval '1 minute' WHERE simkl_user_id=884 AND source='discover' AND request_id=$1`, requestID); err != nil {
		t.Fatal(err)
	}
	h.discovery.hasSnapshot = true
	h.discovery.updatedAt = now
	h.discovery.fetchedAt = now
	h.discovery.sections = recommendationFixture().Sections
	reissued := recommendationsRequestWithID(h, tokens[884], requestID)
	var fresh recommendationsResponse
	if reissued.Code != http.StatusOK || json.Unmarshal(reissued.Body.Bytes(), &fresh) != nil || fresh.ImpressionID == original.ImpressionID {
		t.Fatalf("expired request key did not issue fresh impression: %d %s", reissued.Code, reissued.Body.String())
	}
	h.config.RecommendationRankerEnabled = true
	modeConflict := recommendationsRequestWithID(h, tokens[884], requestID)
	if modeConflict.Code != http.StatusConflict {
		t.Fatalf("replay after ranker mode changed = %d %s", modeConflict.Code, modeConflict.Body.String())
	}
	h.config.RecommendationRankerEnabled = false
	h.discovery.hasSnapshot = true
	h.discovery.updatedAt = now
	h.discovery.fetchedAt = now
	h.discovery.sections = recommendationFixture().Sections
	otherAccount := recommendationsRequestWithID(h, tokens[885], requestID)
	var other recommendationsResponse
	if otherAccount.Code != http.StatusOK || json.Unmarshal(otherAccount.Body.Bytes(), &other) != nil {
		t.Fatalf("other account reused request id = %d %s", otherAccount.Code, otherAccount.Body.String())
	}
	if other.ImpressionID == original.ImpressionID || other.Items[0].CandidateImpressionID == original.Items[0].CandidateImpressionID {
		t.Fatalf("impression identifiers crossed accounts: first=%#v other=%#v", original, other)
	}
	var parentCount, cardCount int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impressions WHERE simkl_user_id=884 AND source='discover' AND request_id=$1`, requestID).Scan(&parentCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impression_cards WHERE simkl_user_id=884 AND impression_id=$1`, fresh.ImpressionID).Scan(&cardCount); err != nil {
		t.Fatal(err)
	}
	if parentCount != 1 || cardCount != len(original.Items) {
		t.Fatalf("persisted impressions parent=%d cards=%d, want 1 and %d", parentCount, cardCount, len(original.Items))
	}
	invalid := recommendationsRequestWithID(h, tokens[884], "not-a-uuid")
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid request id status = %d %s", invalid.Code, invalid.Body.String())
	}
}

func TestRecommendationsPostgresConsentRecheckAndReplayRevocation(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	config := Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32), RecommendationRankerEnabled: true}
	h, tokens := libraryTestHandlerWithConfig(t, db, fixture, config, 886)
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=TRUE WHERE simkl_user_id=886`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source) VALUES($1,886,886,'all','genre','drama','like','user_explicit')`, uuid.New()); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	var feedCalls atomic.Int32
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		feedCalls.Add(1)
		if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=FALSE WHERE simkl_user_id=886`); err != nil {
			t.Errorf("revoke consent during provider fetch: %v", err)
			http.Error(w, "test update failed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Last-Modified", now.Format(http.TimeFormat))
		_, _ = w.Write([]byte(`{"movies":[{"title":"Drama pick","year":2024,"url":"/movies/701/drama-pick","runtime":"1h 20m","genres":["drama"],"ids":{"simkl_id":701}}],"tv":[],"anime":[]}`))
	}))
	defer feed.Close()
	h.discovery = newDiscoveryState()
	h.discovery.client = feed.Client()
	h.discovery.feedURL = feed.URL
	h.now = func() time.Time { return now }
	requestID := uuid.NewString()
	first := recommendationsRequestWithID(h, tokens[886], requestID)
	var computed recommendationsResponse
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &computed) != nil {
		t.Fatalf("recompute after provider fetch = %d %s", first.Code, first.Body.String())
	}
	if len(computed.Items) != 1 || computed.Items[0].ReasonKey == "taste.preference.like" {
		t.Fatalf("ranking leaked taste from before consent revocation: %#v", computed.Items)
	}
	var tasteUsed bool
	if err := db.QueryRow(`SELECT taste_profile_used FROM public.simkl_tonight_impressions WHERE simkl_user_id=886 AND source='discover' AND request_id=$1`, requestID).Scan(&tasteUsed); err != nil || tasteUsed {
		t.Fatalf("fresh result persisted stale taste usage=%t, err=%v", tasteUsed, err)
	}
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=TRUE WHERE simkl_user_id=886`); err != nil {
		t.Fatal(err)
	}
	h.discovery.hasSnapshot = true
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{{ID: "702", Type: "movie", Title: "Drama pick", genres: genrePointer("Drama")}}}, {Type: "show", Items: []discoveryItem{}}, {Type: "anime", Items: []discoveryItem{}}}
	h.discovery.updatedAt, h.discovery.fetchedAt = now, now
	personalizedID := uuid.NewString()
	personalizedRecorder := recommendationsRequestWithID(h, tokens[886], personalizedID)
	var personalized recommendationsResponse
	if personalizedRecorder.Code != http.StatusOK || json.Unmarshal(personalizedRecorder.Body.Bytes(), &personalized) != nil || len(personalized.Items) != 1 || personalized.Items[0].ReasonKey != "taste.preference.like" {
		t.Fatalf("saved preference did not personalize keyed response: %d %s", personalizedRecorder.Code, personalizedRecorder.Body.String())
	}
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=FALSE WHERE simkl_user_id=886`); err != nil {
		t.Fatal(err)
	}
	h.discovery.hasSnapshot = false
	h.discovery.feedURL = ""
	revokedReplay := recommendationsRequestWithID(h, tokens[886], personalizedID)
	if revokedReplay.Code != http.StatusConflict || !strings.Contains(revokedReplay.Body.String(), `"error":"recommendation_request_conflict"`) {
		t.Fatalf("personalized replay after consent revocation = %d %s", revokedReplay.Code, revokedReplay.Body.String())
	}
	if feedCalls.Load() != 1 {
		t.Fatalf("discover provider calls = %d, want only the initial post-auth request", feedCalls.Load())
	}
}

func recommendationsRequest(h *Handler, token string) *httptest.ResponseRecorder {
	return recommendationsRequestWithID(h, token, "")
}

func recommendationsRequestWithID(h *Handler, token, requestID string) *httptest.ResponseRecorder {
	path := "/api/v1/recommendations"
	if requestID != "" {
		path += "?request_id=" + requestID
	}
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.Recommendations(w, r)
	return w
}
