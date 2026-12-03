//go:build integration

package auth

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLibraryRemovalReaddAndDuplicateOrderingPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	type providerState struct {
		activity string
		removed  string
		ids      []int64
		rows     []map[string]any
	}
	state := providerState{activity: "2026-03-01T00:00:00Z", ids: []int64{80801, 80802}, rows: []map[string]any{
		{"show": map[string]any{"title": "First duplicate", "ids": map[string]int64{"simkl": 80801}}, "status": "watching"},
		{"show": map[string]any{"title": "Second duplicate", "ids": map[string]int64{"simkl": 80801}}, "status": "completed"},
		{"show": map[string]any{"title": "Other show", "ids": map[string]int64{"simkl": 80802}}, "status": "watching"},
	}}
	var mu sync.Mutex
	fixture := newBoundaryLibraryFixture(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/users/settings":
			writeFlowJSON(w, http.StatusOK, map[string]any{"account": map[string]any{"id": 808, "type": "free"}})
		case "/sync/activities":
			showActivity := map[string]string{}
			if state.removed != "" {
				showActivity["removed_from_list"] = state.removed
			}
			writeFlowJSON(w, http.StatusOK, map[string]any{"all": state.activity, "tv_shows": showActivity, "movies": map[string]any{}, "anime": map[string]any{}})
		case "/sync/all-items/shows":
			if r.URL.Query().Get("extended") == "simkl_ids_only" {
				rows := make([]map[string]any, 0, len(state.ids))
				for _, id := range state.ids {
					rows = append(rows, map[string]any{"show": map[string]any{"ids": map[string]int64{"simkl": id}}})
				}
				writeFlowJSON(w, http.StatusOK, map[string]any{"shows": rows})
				return
			}
			writeFlowJSON(w, http.StatusOK, map[string]any{"shows": state.rows})
		case "/sync/all-items/movies", "/sync/all-items/anime":
			writeFlowJSON(w, http.StatusOK, map[string]any{strings.TrimPrefix(r.URL.Path, "/sync/all-items/"): []any{}})
		default:
			http.NotFound(w, r)
		}
	})
	h, tokens := libraryTestHandler(t, db, fixture, 808)
	initial := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[808])
	var snapshot librarySnapshot
	if initial.Code != http.StatusOK || json.Unmarshal(initial.Body.Bytes(), &snapshot) != nil {
		t.Fatalf("initial refresh = %d %s", initial.Code, initial.Body.String())
	}
	if len(snapshot.Items) != 2 {
		t.Fatalf("duplicate SIMKL ids were not upserted: %#v", snapshot.Items)
	}
	for _, item := range snapshot.Items {
		if item.ID == "80801" && (item.Title != "Second duplicate" || item.Status != "completed") {
			t.Fatalf("last provider row did not win reorder: %#v", item)
		}
	}

	mu.Lock()
	state.activity = "2026-03-02T00:00:00Z"
	state.removed = state.activity
	state.ids = []int64{80802}
	state.rows = []map[string]any{}
	mu.Unlock()
	removed := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[808])
	if removed.Code != http.StatusOK || strings.Contains(removed.Body.String(), `"id":"80801"`) {
		t.Fatalf("removed item remained in projection: %d %s", removed.Code, removed.Body.String())
	}

	mu.Lock()
	state.activity = "2026-03-03T00:00:00Z"
	state.removed = state.activity
	state.ids = []int64{80801, 80802}
	state.rows = []map[string]any{{"show": map[string]any{"title": "Readded show", "ids": map[string]int64{"simkl": 80801}}, "status": "watching"}}
	mu.Unlock()
	readded := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[808])
	if readded.Code != http.StatusOK || !strings.Contains(readded.Body.String(), `"id":"80801"`) || !strings.Contains(readded.Body.String(), `"title":"Readded show"`) {
		t.Fatalf("readded item was not restored: %d %s", readded.Code, readded.Body.String())
	}
}

func TestLibraryInitialSnapshotRaceAndCoalescedRefreshPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	var activity atomic.Value
	activity.Store("2026-01-01T00:00:00Z")
	var item atomic.Int64
	item.Store(80501)
	var itemCalls atomic.Int32
	mutateAfterFirstPull := atomic.Bool{}
	mutateAfterFirstPull.Store(true)
	entered := make(chan struct{})
	release := make(chan struct{})
	var blockFirstPull atomic.Bool
	blockFirstPull.Store(true)
	fixture := newBoundaryLibraryFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/settings":
			writeFlowJSON(w, http.StatusOK, map[string]any{"account": map[string]any{"id": 805, "type": "free"}})
		case "/sync/activities":
			writeFlowJSON(w, http.StatusOK, map[string]any{"all": activity.Load().(string), "tv_shows": map[string]any{}, "movies": map[string]any{}, "anime": map[string]any{}})
		case "/sync/all-items/shows":
			call := itemCalls.Add(1)
			if call == 1 && blockFirstPull.CompareAndSwap(true, false) {
				close(entered)
				<-release
			}
			id := item.Load()
			writeLibraryRows(w, "shows", id)
			if call == 1 && mutateAfterFirstPull.CompareAndSwap(true, false) {
				activity.Store("2026-01-02T00:00:00Z")
				item.Store(80502)
			}
		case "/sync/all-items/movies", "/sync/all-items/anime":
			writeFlowJSON(w, http.StatusOK, map[string]any{strings.TrimPrefix(r.URL.Path, "/sync/all-items/"): []any{}})
		default:
			http.NotFound(w, r)
		}
	})
	h, tokens := libraryTestHandler(t, db, fixture, 805)
	firstDone := make(chan *httptest.ResponseRecorder, 1)
	go func() { firstDone <- libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[805]) }()
	<-entered
	secondDone := make(chan *httptest.ResponseRecorder, 1)
	go func() { secondDone <- libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[805]) }()
	time.Sleep(100 * time.Millisecond)
	close(release)
	first, second := <-firstDone, <-secondDone
	if first.Code != http.StatusOK || second.Code != http.StatusOK {
		t.Fatalf("overlapping refresh status first=%d second=%d", first.Code, second.Code)
	}
	updated := libraryRequest(h, http.MethodGet, "/api/v1/library", tokens[805])
	if updated.Code != http.StatusOK || !strings.Contains(updated.Body.String(), `"id":"80502"`) {
		t.Fatalf("overlapping refresh missed edit racing initial pull: %d %s", updated.Code, updated.Body.String())
	}
	if got := itemCalls.Load(); got != 2 {
		t.Fatalf("expected initial snapshot and one racing delta, got %d show pulls", got)
	}
	var cursor time.Time
	if err := db.QueryRow(`SELECT activity_cursor FROM public.simkl_library_sync WHERE simkl_user_id=805`).Scan(&cursor); err != nil {
		t.Fatal(err)
	}
	if !cursor.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("edit racing initial snapshot was not committed after overlap: %s", cursor)
	}
}

func TestLibraryRevokeWaitsForImportAndFailedProjectionKeepsCursorPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	var activity atomic.Value
	activity.Store("2026-02-01T00:00:00Z")
	entered := make(chan struct{})
	release := make(chan struct{})
	var blockNext atomic.Bool
	fixture := newBoundaryLibraryFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/settings":
			writeFlowJSON(w, http.StatusOK, map[string]any{"account": map[string]any{"id": 806, "type": "free"}})
		case "/sync/activities":
			writeFlowJSON(w, http.StatusOK, map[string]any{"all": activity.Load().(string), "tv_shows": map[string]any{}, "movies": map[string]any{}, "anime": map[string]any{}})
		case "/sync/all-items/shows":
			if blockNext.CompareAndSwap(true, false) {
				close(entered)
				<-release
			}
			writeLibraryRows(w, "shows", 80601)
		case "/sync/all-items/movies", "/sync/all-items/anime":
			writeFlowJSON(w, http.StatusOK, map[string]any{strings.TrimPrefix(r.URL.Path, "/sync/all-items/"): []any{}})
		default:
			http.NotFound(w, r)
		}
	})
	h, tokens := libraryTestHandler(t, db, fixture, 806)
	initial := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[806])
	if initial.Code != http.StatusOK {
		t.Fatalf("initial refresh status=%d body=%s", initial.Code, initial.Body.String())
	}
	if _, err := db.Exec(`CREATE OR REPLACE FUNCTION public.reject_library_test_item() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test projection failure'; END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER reject_library_test_item BEFORE INSERT OR UPDATE ON public.simkl_library_items FOR EACH ROW EXECUTE FUNCTION public.reject_library_test_item()`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DROP TRIGGER IF EXISTS reject_library_test_item ON public.simkl_library_items`)
		_, _ = db.Exec(`DROP FUNCTION IF EXISTS public.reject_library_test_item()`)
	})
	activity.Store("2026-02-02T00:00:00Z")
	failed := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[806])
	if failed.Code != http.StatusServiceUnavailable {
		t.Fatalf("forced projection failure status=%d body=%s", failed.Code, failed.Body.String())
	}
	var cursor sql.NullTime
	if err := db.QueryRow(`SELECT activity_cursor FROM public.simkl_library_sync WHERE simkl_user_id=806`).Scan(&cursor); err != nil {
		t.Fatal(err)
	}
	if !cursor.Valid || !cursor.Time.Equal(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("projection failure did not preserve prior cursor: %#v", cursor)
	}
	if _, err := db.Exec(`DROP TRIGGER reject_library_test_item ON public.simkl_library_items`); err != nil {
		t.Fatal(err)
	}
	blockNext.Store(true)
	refreshDone := make(chan *httptest.ResponseRecorder, 1)
	go func() { refreshDone <- libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[806]) }()
	<-entered
	revoked := make(chan error, 1)
	go func() {
		_, err := db.Exec(`UPDATE public.simkl_members SET status='revoked',access_token_ciphertext=NULL,refresh_token_ciphertext=NULL,access_expires_at=NULL,revoked_at=now() WHERE simkl_user_id=806`)
		revoked <- err
	}()
	select {
	case err := <-revoked:
		t.Fatalf("revocation passed an in-flight library import: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if response := <-refreshDone; response.Code != http.StatusOK {
		t.Fatalf("in-flight import status=%d body=%s", response.Code, response.Body.String())
	}
	if err := <-revoked; err != nil {
		t.Fatal(err)
	}
	if response := libraryRequest(h, http.MethodGet, "/api/v1/library", tokens[806]); response.Code != http.StatusUnauthorized {
		t.Fatalf("revoked member read status=%d", response.Code)
	}

}

func TestLibraryProviderPayloadBounds(t *testing.T) {
	if len([]byte(strings.Repeat("x", maxProviderJSONBytes+1))) <= maxProviderJSONBytes {
		t.Fatal("test payload does not exceed the provider response bound")
	}
	var target map[string]any
	err := decodeProviderJSON(strings.NewReader(strings.Repeat(" ", maxProviderJSONBytes+1)), &target)
	if err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("oversize provider JSON was not rejected: %v", err)
	}
	rows := make([]json.RawMessage, maxLibraryItemsPerRequest+1)
	for i := range rows {
		rows[i] = json.RawMessage(`{"show":{"title":"x","ids":{"simkl":1}},"status":"watching"}`)
	}
	body, err := json.Marshal(map[string]any{"shows": rows})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string][]json.RawMessage
	if err := decodeProviderJSON(strings.NewReader(string(body)), &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded["shows"]) <= maxLibraryItemsPerRequest {
		t.Fatalf("test item count %d does not exceed provider bound", len(decoded["shows"]))
	}
	statusRows := make([]json.RawMessage, maxLibraryItemsPerRequest+1)
	for i := range statusRows {
		statusRows[i] = json.RawMessage(`{"show":{"title":"x","ids":{"simkl":1}},"status":"watching"}`)
	}
	statusBody, err := json.Marshal(map[string]any{"shows": statusRows})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sync/all-items/shows" {
			writeFlowJSON(w, http.StatusBadRequest, map[string]any{"error": "max_items"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(statusBody)
	}))
	defer server.Close()
	providerClient := &provider{client: server.Client(), apiBase: server.URL}
	if _, _, err := providerClient.getLibraryItemsRequest(t.Context(), "token", "shows", nil); err == nil {
		t.Fatal("provider accepted an item response above the request limit")
	}
	_, _, err = providerClient.getLibraryItems(t.Context(), "token", "shows", nil)
	if err == nil || !strings.Contains(err.Error(), "response exceeds item limit") {
		t.Fatalf("provider accepted status response above the item limit: %v", err)
	}
	statusRows = statusRows[:maxLibraryItemsPerRequest]
	statusBody, err = json.Marshal(map[string]any{"shows": statusRows})
	if err != nil {
		t.Fatal(err)
	}
	movieRows := make([]json.RawMessage, maxLibraryItemsPerRequest)
	for i := range movieRows {
		movieRows[i] = json.RawMessage(`{"movie":{"title":"x","ids":{"simkl":1}},"status":"completed"}`)
	}
	movieBody, err := json.Marshal(map[string]any{"movies": movieRows})
	if err != nil {
		t.Fatal(err)
	}
	aggregateServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sync/activities" {
			writeFlowJSON(w, http.StatusOK, map[string]any{"all": "2026-04-01T00:00:00Z"})
			return
		}
		if strings.Count(r.URL.Path, "/") == 3 {
			writeFlowJSON(w, http.StatusBadRequest, map[string]string{"error": "max_items"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/movies/") {
			_, _ = w.Write(movieBody)
		} else {
			_, _ = w.Write(statusBody)
		}
	}))
	defer aggregateServer.Close()
	aggregateHandler := &Handler{provider: provider{client: aggregateServer.Client(), apiBase: aggregateServer.URL}}
	activities := libraryActivities{"all": json.RawMessage(`"2026-04-01T00:00:00Z"`)}
	newCursor := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	_, _, _, err = aggregateHandler.fetchLibraryDelta(t.Context(), "token", sql.NullTime{}, &newCursor, activities)
	if err == nil || !strings.Contains(err.Error(), "sync exceeds supported item limit") {
		t.Fatalf("provider accepted an aggregate sync above the item limit: %v", err)
	}
}

func newBoundaryLibraryFixture(t *testing.T, handler http.HandlerFunc) *libraryFixture {
	t.Helper()
	f := newLibraryFixture(t)
	f.server.Close()
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !strings.HasPrefix(token, "access-") {
			writeFlowJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_token"})
			return
		}
		handler(w, r)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func writeLibraryRows(w http.ResponseWriter, media string, id int64) {
	entity := "show"
	if media == "movies" {
		entity = "movie"
	}
	writeFlowJSON(w, http.StatusOK, map[string]any{media: []any{map[string]any{entity: map[string]any{"title": "Boundary fixture", "ids": map[string]string{"simkl": strconv.FormatInt(id, 10)}}, "status": "watching"}}})
}
