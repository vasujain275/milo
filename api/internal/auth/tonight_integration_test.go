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

	"github.com/google/uuid"
)

func TestTonightPostgresPersistsAndReplaysWithoutDiscovery(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 951, 952)
	now := time.Now().UTC().Truncate(time.Second)
	h.now = func() time.Time { return now }
	var feedCalls atomic.Int32
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		feedCalls.Add(1)
		w.Header().Set("Last-Modified", now.Format(http.TimeFormat))
		_, _ = w.Write([]byte(`{"movies":[{"title":"Short pick","year":2024,"url":"/movies/700/short-pick","runtime":"1h 20m","ids":{"simkl_id":700}}],"tv":[],"anime":[]}`))
	}))
	defer feed.Close()
	h.discovery = newDiscoveryState()
	h.discovery.client = feed.Client()
	h.discovery.feedURL = feed.URL
	body := `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","constraints":{"available_minutes":90}}`
	first := sendTonightRequest(h, tokens[951], body)
	var initial tonightResponse
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &initial) != nil {
		t.Fatalf("initial Tonight = %d %s", first.Code, first.Body.String())
	}
	if initial.Status != "ready" || initial.Source != "SIMKL" || len(initial.Items) != 1 || initial.Items[0].ID != "700" || initial.Items[0].ConstraintMatch["available_minutes"] != "matched" {
		t.Fatalf("initial Tonight response = %#v", initial)
	}
	if feedCalls.Load() != 1 {
		t.Fatalf("initial shared Discovery calls = %d, want 1", feedCalls.Load())
	}
	replay := sendTonightRequest(h, tokens[951], body)
	if replay.Code != http.StatusOK || replay.Body.String() != first.Body.String() {
		t.Fatalf("retry did not replay exact response: initial=%d %s retry=%d %s", first.Code, first.Body.String(), replay.Code, replay.Body.String())
	}
	if feedCalls.Load() != 1 {
		t.Fatalf("retry called Discovery; calls=%d", feedCalls.Load())
	}
	conflict := sendTonightRequest(h, tokens[951], `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","media_types":["show"]}`)
	if conflict.Code != http.StatusConflict || !strings.Contains(conflict.Body.String(), `"error":"recommendation_request_conflict"`) {
		t.Fatalf("request ID conflict = %d %s", conflict.Code, conflict.Body.String())
	}
	otherOwner := sendTonightRequest(h, tokens[952], body)
	var other tonightResponse
	if otherOwner.Code != http.StatusOK || json.Unmarshal(otherOwner.Body.Bytes(), &other) != nil || other.ImpressionID == initial.ImpressionID {
		t.Fatalf("other account did not receive its own impression: %d %s", otherOwner.Code, otherOwner.Body.String())
	}
	var parents, cards int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impressions`).Scan(&parents); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impression_cards`).Scan(&cards); err != nil {
		t.Fatal(err)
	}
	if parents != 2 || cards != 2 {
		t.Fatalf("persisted impressions/cards = %d/%d, want 2/2", parents, cards)
	}
}

func TestTonightPostgresFencesSharedImpressionSourceAndRequestNamespace(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 951)
	now := time.Now().UTC().Truncate(time.Second)
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Last-Modified", now.Format(http.TimeFormat))
		_, _ = w.Write([]byte(`{"movies":[{"title":"Short pick","year":2024,"url":"/movies/700/short-pick","runtime":"1h 20m","ids":{"simkl_id":700}}],"tv":[],"anime":[]}`))
	}))
	defer feed.Close()
	h.discovery = newDiscoveryState()
	h.discovery.client = feed.Client()
	h.discovery.feedURL = feed.URL
	h.now = func() time.Time { return now }

	requestID := uuid.NewString()
	tonight := sendTonightRequest(h, tokens[951], `{"request_id":"`+requestID+`","constraints":{"available_minutes":90}}`)
	var tonightResult tonightResponse
	if tonight.Code != http.StatusOK || json.Unmarshal(tonight.Body.Bytes(), &tonightResult) != nil || len(tonightResult.Items) != 1 {
		t.Fatalf("Tonight result = %d %s", tonight.Code, tonight.Body.String())
	}

	discoverImpressionID, discoverCardID := uuid.New(), uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions
(id,simkl_user_id,member_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,source)
VALUES($1,951,951,$2,decode(repeat('cd',32),'hex'),'{}','{}',false,'discover')`, discoverImpressionID, requestID); err != nil {
		t.Fatalf("insert Discover impression sharing the Tonight request ID: %v", err)
	}
	cardJSON, err := json.Marshal(map[string]any{
		"candidate_impression_id": discoverCardID.String(),
		"type":                    "movie",
		"id":                      "700",
		"title":                   "Discover pick",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards
(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card)
VALUES($1,951,$2,'movie',700,0,$3::jsonb)`, discoverCardID, discoverImpressionID, cardJSON); err != nil {
		t.Fatalf("insert Discover card: %v", err)
	}
	var sources int
	if err := db.QueryRow(`SELECT count(DISTINCT source) FROM public.simkl_tonight_impressions WHERE simkl_user_id=951 AND request_id=$1`, requestID).Scan(&sources); err != nil {
		t.Fatal(err)
	}
	if sources != 2 {
		t.Fatalf("same-owner request ID was not isolated by source: found %d sources", sources)
	}

	refinement := sendTonightRequest(h, tokens[951], `{"request_id":"`+uuid.NewString()+`","refine_from":{"impression_id":"`+discoverImpressionID.String()+`","candidate_impression_id":"`+discoverCardID.String()+`"},"refinement_kind":"shorter"}`)
	if refinement.Code != http.StatusNotFound || !strings.Contains(refinement.Body.String(), `"error":"refinement_not_found"`) {
		t.Fatalf("Discover card was accepted as a Tonight refinement: %d %s", refinement.Code, refinement.Body.String())
	}
}

func TestTonightPostgresUnavailableRetryNoFitAndStaleCache(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 956)
	now := time.Now().UTC().Truncate(time.Second)
	var feedCalls atomic.Int32
	feedState := "unavailable"
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		feedCalls.Add(1)
		if feedState == "unavailable" {
			http.Error(w, "provider unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Last-Modified", now.Format(http.TimeFormat))
		if feedState == "empty" {
			_, _ = w.Write([]byte(`{"movies":[],"tv":[],"anime":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"movies":[{"title":"Cached pick","year":2024,"url":"/movies/956/cached-pick","ids":{"simkl_id":956}}],"tv":[],"anime":[]}`))
	}))
	defer feed.Close()
	h.discovery = newDiscoveryState()
	h.discovery.client = feed.Client()
	h.discovery.feedURL = feed.URL
	h.now = func() time.Time { return now }

	requestID := uuid.NewString()
	body := `{"request_id":"` + requestID + `"}`
	unavailable := sendTonightRequest(h, tokens[956], body)
	if unavailable.Code != http.StatusServiceUnavailable || !strings.Contains(unavailable.Body.String(), `"error":"recommendations_unavailable"`) {
		t.Fatalf("initial provider outage = %d %s", unavailable.Code, unavailable.Body.String())
	}
	var parentCount, cardCount int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impressions WHERE simkl_user_id=956 AND request_id=$1`, requestID).Scan(&parentCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impression_cards WHERE simkl_user_id=956`).Scan(&cardCount); err != nil {
		t.Fatal(err)
	}
	if parentCount != 0 || cardCount != 0 {
		t.Fatalf("provider outage persisted a partial result: impressions/cards=%d/%d", parentCount, cardCount)
	}
	feedState = "empty"
	now = now.Add(discoveryRetryFor + time.Second)
	noFit := sendTonightRequest(h, tokens[956], body)
	var empty tonightResponse
	if noFit.Code != http.StatusOK || json.Unmarshal(noFit.Body.Bytes(), &empty) != nil || empty.Status != "no_fit" || len(empty.Items) != 0 || !containsString(empty.NoFitAxes, "media_type") {
		t.Fatalf("empty candidate pool = %d %s", noFit.Code, noFit.Body.String())
	}
	replay := sendTonightRequest(h, tokens[956], body)
	if replay.Code != http.StatusOK || replay.Body.String() != noFit.Body.String() || feedCalls.Load() != 2 {
		t.Fatalf("no-fit retry did not replay exactly: code=%d calls=%d body=%s", replay.Code, feedCalls.Load(), replay.Body.String())
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impressions WHERE simkl_user_id=956 AND request_id=$1`, requestID).Scan(&parentCount); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_tonight_impression_cards WHERE simkl_user_id=956`).Scan(&cardCount); err != nil {
		t.Fatal(err)
	}
	if parentCount != 1 || cardCount != 0 {
		t.Fatalf("persisted no-fit result/cards=%d/%d, want 1/0", parentCount, cardCount)
	}

	// A cached provider snapshot remains usable during an outage and is marked stale.
	h.discovery = newDiscoveryState()
	h.discovery.client = feed.Client()
	h.discovery.feedURL = feed.URL
	feedState = "cached"
	now = now.Add(time.Second)
	cached := sendTonightRequest(h, tokens[956], `{"request_id":"`+uuid.NewString()+`"}`)
	var cachedResult tonightResponse
	if cached.Code != http.StatusOK || json.Unmarshal(cached.Body.Bytes(), &cachedResult) != nil || cachedResult.Status != "ready" || cachedResult.Stale {
		t.Fatalf("initial cache snapshot = %d %s", cached.Code, cached.Body.String())
	}
	feedState = "unavailable"
	now = now.Add(discoveryFreshFor + time.Second)
	stale := sendTonightRequest(h, tokens[956], `{"request_id":"`+uuid.NewString()+`"}`)
	var staleResult tonightResponse
	if stale.Code != http.StatusOK || json.Unmarshal(stale.Body.Bytes(), &staleResult) != nil || !staleResult.Stale || len(staleResult.Items) != 1 || staleResult.Items[0].ID != "956" {
		t.Fatalf("stale cache fallback = %d %s", stale.Code, stale.Body.String())
	}
}

func TestTonightGroupPromptReplaysWithoutPersistingPromptOrWritingTaste(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 955)
	now := time.Now().UTC().Truncate(time.Second)
	var feedCalls atomic.Int32
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		feedCalls.Add(1)
		w.Header().Set("Last-Modified", now.Format(http.TimeFormat))
		_, _ = w.Write([]byte(`{"movies":[{"title":"Comedy pick","year":2024,"url":"/movies/810/comedy","genres":["Comedy"],"ids":{"simkl_id":810}},{"title":"Mystery pick","year":2023,"url":"/movies/811/mystery","genres":["Mystery"],"ids":{"simkl_id":811}}],"tv":[],"anime":[]}`))
	}))
	defer feed.Close()
	h.discovery = newDiscoveryState()
	h.discovery.client = feed.Client()
	h.discovery.feedURL = feed.URL
	requestID := uuid.NewString()
	body := `{"request_id":"` + requestID + `","constraints":{"together":true,"viewer_count":2,"group_prompt":"mystery"}}`
	var tasteCount int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id=955`).Scan(&tasteCount); err != nil {
		t.Fatal(err)
	}
	first := sendTonightRequest(h, tokens[955], body)
	var result tonightResponse
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &result) != nil || len(result.Items) != 2 || result.Items[0].ID != "811" || result.Items[0].ReasonKey != "group_genre_fit" {
		t.Fatalf("group genre pick = %d %s", first.Code, first.Body.String())
	}
	var storedControls, storedResponse string
	if err := db.QueryRow(`SELECT controls::text,response::text FROM public.simkl_tonight_impressions WHERE simkl_user_id=955 AND request_id=$1`, requestID).Scan(&storedControls, &storedResponse); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(storedControls, "group_prompt") || strings.Contains(storedResponse, "group_prompt") {
		t.Fatalf("raw group prompt was stored outside the request fingerprint: controls=%s response=%s", storedControls, storedResponse)
	}
	var savedControls tonightControls
	if err := json.Unmarshal([]byte(storedControls), &savedControls); err != nil || !savedControls.Together || savedControls.ViewerCount == nil || *savedControls.ViewerCount != 2 {
		t.Fatalf("stored group session provenance = %#v, err=%v", savedControls, err)
	}
	replay := sendTonightRequest(h, tokens[955], body)
	if replay.Code != http.StatusOK || replay.Body.String() != first.Body.String() || feedCalls.Load() != 1 {
		t.Fatalf("group prompt retry did not replay exactly: code=%d calls=%d body=%s", replay.Code, feedCalls.Load(), replay.Body.String())
	}
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id=955`).Scan(&tasteCount); err != nil || tasteCount != 0 {
		t.Fatalf("group prompt changed taste memory: count=%d err=%v", tasteCount, err)
	}
}

func TestTonightTasteReplayStopsAfterConsentRevocation(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 953)
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=TRUE WHERE simkl_user_id=953`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_taste_preferences(id,simkl_user_id,member_user_id,scope,preference_key,value,polarity,source) VALUES($1,953,953,'all','genre','drama','like','user_explicit')`, uuid.New()); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	var feedCalls atomic.Int32
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		feedCalls.Add(1)
		w.Header().Set("Last-Modified", now.Format(http.TimeFormat))
		_, _ = w.Write([]byte(`{"movies":[{"title":"Drama pick","year":2024,"url":"/movies/701/drama-pick","runtime":"1h 20m","genres":["drama"],"ids":{"simkl_id":701}}],"tv":[],"anime":[]}`))
	}))
	defer feed.Close()
	h.discovery = newDiscoveryState()
	h.discovery.client = feed.Client()
	h.discovery.feedURL = feed.URL
	requestID := uuid.NewString()
	body := `{"request_id":"` + requestID + `","use_taste_profile":true,"constraints":{"together":true,"viewer_count":2}}`
	first := sendTonightRequest(h, tokens[953], body)
	var initial tonightResponse
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &initial) != nil || !initial.TasteProfileUsed {
		t.Fatalf("taste-personalized Tonight = %d %s", first.Code, first.Body.String())
	}
	if len(initial.Items) != 1 || len(initial.Items[0].EvidenceIDs) != 1 {
		t.Fatalf("Tonight response lacks saved-preference evidence: %#v", initial.Items)
	}
	tasteRows := func() string {
		t.Helper()
		var rows string
		if err := db.QueryRow(`SELECT COALESCE(jsonb_agg(to_jsonb(p) ORDER BY p.id)::text,'[]') FROM public.simkl_taste_preferences p WHERE simkl_user_id=953`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	assertTasteState := func(enabled bool, preferenceCount int, wantRows string) {
		t.Helper()
		var gotEnabled bool
		var gotPreferences int
		if err := db.QueryRow(`SELECT taste_memory_enabled FROM public.simkl_members WHERE simkl_user_id=953`).Scan(&gotEnabled); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`SELECT count(*) FROM public.simkl_taste_preferences WHERE simkl_user_id=953`).Scan(&gotPreferences); err != nil {
			t.Fatal(err)
		}
		if gotEnabled != enabled || gotPreferences != preferenceCount || tasteRows() != wantRows {
			t.Fatalf("unexpected taste state: enabled/count=%t/%d, want %t/%d", gotEnabled, gotPreferences, enabled, preferenceCount)
		}
	}
	initialTasteRows := tasteRows()
	assertTasteState(true, 1, initialTasteRows)
	replay := sendTonightRequest(h, tokens[953], body)
	if replay.Code != http.StatusOK || replay.Body.String() != first.Body.String() {
		t.Fatalf("unchanged taste retry did not replay exact response: %d %s", replay.Code, replay.Body.String())
	}
	assertTasteState(true, 1, initialTasteRows)
	if _, err := db.Exec(`UPDATE public.simkl_taste_preferences SET value='comedy' WHERE simkl_user_id=953`); err != nil {
		t.Fatal(err)
	}
	changed := sendTonightRequest(h, tokens[953], body)
	if changed.Code != http.StatusConflict || !strings.Contains(changed.Body.String(), `"error":"taste_profile_changed"`) {
		t.Fatalf("retry after taste edit = %d %s", changed.Code, changed.Body.String())
	}
	editedTasteRows := tasteRows()
	assertTasteState(true, 1, editedTasteRows)
	if _, err := db.Exec(`UPDATE public.simkl_taste_preferences SET value='drama' WHERE simkl_user_id=953`); err != nil {
		t.Fatal(err)
	}
	consentedTasteRows := tasteRows()
	requestID = uuid.NewString()
	body = `{"request_id":"` + requestID + `","use_taste_profile":true}`
	second := sendTonightRequest(h, tokens[953], body)
	if second.Code != http.StatusOK {
		t.Fatalf("second taste request = %d %s", second.Code, second.Body.String())
	}
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=FALSE WHERE simkl_user_id=953`); err != nil {
		t.Fatal(err)
	}
	disabledRetry := sendTonightRequest(h, tokens[953], body)
	if disabledRetry.Code != http.StatusConflict || !strings.Contains(disabledRetry.Body.String(), `"error":"taste_profile_changed"`) {
		t.Fatalf("retry after consent revocation = %d %s", disabledRetry.Code, disabledRetry.Body.String())
	}
	assertTasteState(false, 1, consentedTasteRows)
	if _, err := db.Exec(`UPDATE public.simkl_members SET taste_memory_enabled=TRUE WHERE simkl_user_id=953`); err != nil {
		t.Fatal(err)
	}
	requestID = uuid.NewString()
	body = `{"request_id":"` + requestID + `","use_taste_profile":true}`
	third := sendTonightRequest(h, tokens[953], body)
	if third.Code != http.StatusOK {
		t.Fatalf("third taste request = %d %s", third.Code, third.Body.String())
	}
	if _, err := db.Exec(`DELETE FROM public.simkl_taste_preferences WHERE simkl_user_id=953`); err != nil {
		t.Fatal(err)
	}
	deletedRetry := sendTonightRequest(h, tokens[953], body)
	if deletedRetry.Code != http.StatusConflict || !strings.Contains(deletedRetry.Body.String(), `"error":"taste_profile_changed"`) {
		t.Fatalf("retry after taste deletion = %d %s", deletedRetry.Code, deletedRetry.Body.String())
	}
	assertTasteState(true, 0, "[]")
	if feedCalls.Load() != 1 {
		t.Fatalf("taste requests did not reuse the shared Discovery snapshot; calls=%d, want 1", feedCalls.Load())
	}
}

func TestTonightRefinementPersistsOwnerScopedLinksAndInheritedControls(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 961, 962)
	now := time.Now().UTC().Truncate(time.Second)
	var feedCalls atomic.Int32
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		feedCalls.Add(1)
		w.Header().Set("Last-Modified", now.Format(http.TimeFormat))
		_, _ = w.Write([]byte(`{"movies":[{"title":"Prior pick","year":2024,"url":"/movies/810/prior-pick","runtime":"1h 52m","genres":["Drama","Mystery"],"ids":{"simkl_id":810}},{"title":"Similar shorter pick","year":2023,"url":"/movies/811/shorter-pick","runtime":"1h 30m","genres":["Drama"],"ids":{"simkl_id":811}},{"title":"Horror pick","year":2022,"url":"/movies/812/horror-pick","runtime":"1h 20m","genres":["Horror"],"ids":{"simkl_id":812}}],"tv":[],"anime":[]}`))
	}))
	defer feed.Close()
	h.discovery = newDiscoveryState()
	h.discovery.client = feed.Client()
	h.discovery.feedURL = feed.URL
	firstID := uuid.NewString()
	firstBody := `{"request_id":"` + firstID + `","media_types":["movie"],"constraints":{"available_minutes":180,"together":true,"viewer_count":2}}`
	first := sendTonightRequest(h, tokens[961], firstBody)
	var initial tonightResponse
	if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &initial) != nil || initial.Status != "ready" || len(initial.Items) != 3 || initial.Items[0].ID != "810" {
		t.Fatalf("initial pick = %d %s", first.Code, first.Body.String())
	}
	refinementID := uuid.NewString()
	refinementBody := `{"request_id":"` + refinementID + `","refine_from":{"impression_id":"` + initial.ImpressionID + `","candidate_impression_id":"` + initial.Items[0].CandidateImpressionID + `"},"refinement_kind":"shorter"}`
	refined := sendTonightRequest(h, tokens[961], refinementBody)
	var shorter tonightResponse
	if refined.Code != http.StatusOK || json.Unmarshal(refined.Body.Bytes(), &shorter) != nil || shorter.ImpressionID == initial.ImpressionID || shorter.Status != "ready" || len(shorter.Items) == 0 || shorter.Items[0].ID == "810" {
		t.Fatalf("shorter refinement = %d %s", refined.Code, refined.Body.String())
	}
	if shorter.Items[0].ConstraintMatch["available_minutes"] != "matched" || shorter.Items[0].Reason != "Shorter than Prior pick using verified runtimes." {
		t.Fatalf("shorter refinement lacks verified evidence: %#v", shorter.Items[0])
	}
	var parentID, cardID uuid.UUID
	var controls []byte
	if err := db.QueryRow(`SELECT refine_from_impression_id,refine_from_candidate_id,controls FROM public.simkl_tonight_impressions WHERE simkl_user_id=961 AND request_id=$1`, refinementID).Scan(&parentID, &cardID, &controls); err != nil {
		t.Fatal(err)
	}
	var saved tonightControls
	if err := json.Unmarshal(controls, &saved); err != nil {
		t.Fatal(err)
	}
	if parentID.String() != initial.ImpressionID || cardID.String() != initial.Items[0].CandidateImpressionID || saved.AvailableMinutes == nil || *saved.AvailableMinutes != 111 || !saved.Together || saved.ViewerCount == nil || *saved.ViewerCount != 2 {
		t.Fatalf("refinement links/effective controls = %s %s %#v", parentID, cardID, saved)
	}
	replay := sendTonightRequest(h, tokens[961], refinementBody)
	if replay.Code != http.StatusOK || replay.Body.String() != refined.Body.String() || feedCalls.Load() != 1 {
		t.Fatalf("refinement replay was not exact/no-provider: %d calls=%d %s", replay.Code, feedCalls.Load(), replay.Body.String())
	}
	if _, err := uuid.Parse(shorter.Items[0].CandidateImpressionID); err != nil {
		t.Fatalf("refined card ID is not a UUID: %v", err)
	}
	foreign := sendTonightRequest(h, tokens[962], `{"request_id":"`+uuid.NewString()+`","refine_from":{"impression_id":"`+initial.ImpressionID+`","candidate_impression_id":"`+initial.Items[0].CandidateImpressionID+`"},"refinement_kind":"more_like_this"}`)
	if foreign.Code != http.StatusNotFound || !strings.Contains(foreign.Body.String(), `"error":"refinement_not_found"`) || feedCalls.Load() != 1 {
		t.Fatalf("foreign refinement reference = %d calls=%d %s", foreign.Code, feedCalls.Load(), foreign.Body.String())
	}
	mismatched := sendTonightRequest(h, tokens[961], `{"request_id":"`+uuid.NewString()+`","refine_from":{"impression_id":"`+shorter.ImpressionID+`","candidate_impression_id":"`+initial.Items[0].CandidateImpressionID+`"},"refinement_kind":"less_scary"}`)
	if mismatched.Code != http.StatusNotFound || !strings.Contains(mismatched.Body.String(), `"error":"refinement_not_found"`) || feedCalls.Load() != 1 {
		t.Fatalf("mismatched refinement reference = %d calls=%d %s", mismatched.Code, feedCalls.Load(), mismatched.Body.String())
	}
}

func sendTonightRequest(h *Handler, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/recommendations/tonight", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.Tonight(w, r)
	return w
}
