//go:build integration

package auth

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestWatchlistOperationUUIDIsAccountScopedPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 811, 812)
	opID := uuid.NewString()
	request := watchlistRequestBody{OperationID: opID, Action: "submit", Type: "show", ID: "81101", Status: "plantowatch", ExpectedStatus: stringPointer("watching")}
	created := sendWatchlistRequest(h, tokens[811], request)
	if created.Code != http.StatusOK {
		t.Fatalf("owner submit = %d %s", created.Code, created.Body.String())
	}
	var ownerResponse watchlistOperationResponse
	if err := json.Unmarshal(created.Body.Bytes(), &ownerResponse); err != nil || ownerResponse.OperationID != opID || ownerResponse.State != "accepted" {
		t.Fatalf("owner response = %#v, err=%v; body=%s", ownerResponse, err, created.Body.String())
	}
	before := fixture.counts(812)
	delete(before, "users/settings")

	for _, action := range []string{"submit", "verify", "retry"} {
		attempt := request
		attempt.Action = action
		if action != "submit" {
			attempt.ExpectedStatus = nil
		}
		response := sendWatchlistRequest(h, tokens[812], attempt)
		want := http.StatusNotFound
		if action == "submit" {
			want = http.StatusConflict
		}
		if response.Code != want {
			t.Fatalf("other account %s = %d %s, want %d", action, response.Code, response.Body.String(), want)
		}
	}
	after := fixture.counts(812)
	// Identity validation runs before operation authorization.
	delete(after, "users/settings")
	if len(after) != len(before) {
		t.Fatalf("unauthorized operation ID caused provider tracking requests: before=%v after=%v", before, after)
	}
	for key, count := range before {
		if after[key] != count {
			t.Fatalf("unauthorized operation ID changed provider tracking request count %q: before=%v after=%v", key, before, after)
		}
	}
}

func TestWatchlistConcurrentSameTargetClaimPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 813)
	requests := []watchlistRequestBody{
		{OperationID: uuid.NewString(), Action: "submit", Type: "show", ID: "81301", Status: "plantowatch", ExpectedStatus: stringPointer("watching")},
		{OperationID: uuid.NewString(), Action: "submit", Type: "show", ID: "81301", Status: "plantowatch", ExpectedStatus: stringPointer("watching")},
	}
	responses := make([]*httptest.ResponseRecorder, len(requests))
	var wg sync.WaitGroup
	for i := range requests {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			responses[i] = sendWatchlistRequest(h, tokens[813], requests[i])
		}(i)
	}
	wg.Wait()
	var canonical string
	for i, response := range responses {
		if response.Code != http.StatusOK {
			t.Fatalf("concurrent submit %d = %d %s", i, response.Code, response.Body.String())
		}
		var decoded watchlistOperationResponse
		if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.State != "accepted" {
			t.Fatalf("concurrent submit %d state=%q body=%s", i, decoded.State, response.Body.String())
		}
		if canonical == "" {
			canonical = decoded.OperationID
		} else if canonical != decoded.OperationID {
			t.Fatalf("same-target submits did not coalesce: %q != %q", canonical, decoded.OperationID)
		}
	}
	if got := fixture.counts(813)["add-to-list"]; got != 1 {
		t.Fatalf("same-target concurrent submits sent %d provider writes, want 1; counts=%v", got, fixture.counts(813))
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_watchlist_operations WHERE simkl_user_id=813 AND media_type='show' AND simkl_item_id=81301`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("same-target concurrent submits created %d durable rows, want 1", count)
	}
}

func TestWatchlistStrandedSubmitReplayIsVerifyOnlyPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 814)
	opID := uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_watchlist_operations(id,simkl_user_id,media_type,simkl_item_id,requested_status,expected_status,state) VALUES($1,814,'show',81401,'plantowatch','watching','submitting')`, opID); err != nil {
		t.Fatal(err)
	}
	req := watchlistRequestBody{OperationID: opID.String(), Action: "submit", Type: "show", ID: "81401", Status: "plantowatch", ExpectedStatus: stringPointer("watching")}
	response := sendWatchlistRequest(h, tokens[814], req)
	var decoded watchlistOperationResponse
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &decoded) != nil || decoded.State != "uncertain" || !decoded.CanVerify {
		t.Fatalf("stranded submit replay = %d %#v %s", response.Code, decoded, response.Body.String())
	}
	counts := fixture.counts(814)
	delete(counts, "users/settings")
	if len(counts) != 0 {
		t.Fatalf("stranded submit replay made provider tracking calls instead of requiring verification: %v", counts)
	}
}

func TestWatchlistRetryClaimsProofOncePostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 815)
	opID := seedRetryableWatchlistOperation(t, db, 815, 81501)
	req := watchlistRequestBody{OperationID: opID.String(), Action: "retry", Type: "show", ID: "81501", Status: "plantowatch"}

	responses := make([]*httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for i := range responses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			responses[i] = sendWatchlistRequest(h, tokens[815], req)
		}(i)
	}
	wg.Wait()
	successes := 0
	for _, response := range responses {
		if response.Code == http.StatusOK {
			var decoded watchlistOperationResponse
			if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil {
				t.Fatal(err)
			}
			if decoded.State != "accepted" {
				t.Fatalf("retry success state=%q body=%s", decoded.State, response.Body.String())
			}
			successes++
		} else if response.Code != http.StatusConflict {
			t.Fatalf("concurrent retry = %d %s, want 200 or 409", response.Code, response.Body.String())
		}
	}
	if successes != 1 || fixture.counts(815)["add-to-list"] != 1 {
		t.Fatalf("retry proof was not claimed exactly once: successes=%d counts=%v", successes, fixture.counts(815))
	}
}

func TestWatchlistRetryRequiresFreshExpectedStatusPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 816)
	fixture.setStatus(816, "completed")
	opID := seedRetryableWatchlistOperation(t, db, 816, 81601)
	req := watchlistRequestBody{OperationID: opID.String(), Action: "retry", Type: "show", ID: "81601", Status: "plantowatch"}
	response := sendWatchlistRequest(h, tokens[816], req)
	var decoded watchlistOperationResponse
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &decoded) != nil || decoded.State != "rejected" {
		t.Fatalf("stale expected status retry = %d %#v %s", response.Code, decoded, response.Body.String())
	}
	if counts := fixture.counts(816); counts["add-to-list"] != 0 || counts["all-items/shows"] != 1 {
		t.Fatalf("stale expected status caused write or skipped fresh read: %v", counts)
	}
}

func TestWatchlistRetryCooldownAndAmbiguousResultRequireFreshVerifyPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	for _, tc := range []struct {
		name       string
		failure    int
		firstState string
		advance    time.Duration
	}{
		{name: "429 cooldown", failure: http.StatusTooManyRequests, firstState: "temporarily_unavailable", advance: 3 * time.Second},
		{name: "ambiguous 502", failure: http.StatusBadGateway, firstState: "uncertain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := flowDatabase(t)
			fixture := newLibraryFixture(t)
			h, tokens := libraryTestHandler(t, db, fixture, 817)
			now := time.Now().UTC()
			h.now = func() time.Time { return now }
			opID := seedRetryableWatchlistOperation(t, db, 817, 81701)
			fixture.failNext("add-to-list", 817, tc.failure)
			req := watchlistRequestBody{OperationID: opID.String(), Action: "retry", Type: "show", ID: "81701", Status: "plantowatch"}
			first := sendWatchlistRequest(h, tokens[817], req)
			var decoded watchlistOperationResponse
			if first.Code != http.StatusOK || json.Unmarshal(first.Body.Bytes(), &decoded) != nil || decoded.State != tc.firstState {
				t.Fatalf("first retry = %d %#v %s", first.Code, decoded, first.Body.String())
			}
			if tc.failure == http.StatusTooManyRequests && (first.Header().Get("Retry-After") == "" || !decoded.CanVerify || decoded.CanRetry) {
				t.Fatalf("429 retry response did not advertise verify-only cooldown: %#v %s", first.Header(), first.Body.String())
			}
			callsAfterFailure := fixture.counts(817)
			if tc.failure == http.StatusTooManyRequests {
				blocked := sendWatchlistRequest(h, tokens[817], req)
				if blocked.Code != http.StatusOK || blocked.Header().Get("Retry-After") == "" {
					t.Fatalf("retry during cooldown = %d %#v %s", blocked.Code, blocked.Header(), blocked.Body.String())
				}
				if after := fixture.counts(817); after["add-to-list"] != callsAfterFailure["add-to-list"] || after["all-items/shows"] != callsAfterFailure["all-items/shows"] {
					t.Fatalf("cooldown retry contacted provider: before=%v after=%v", callsAfterFailure, after)
				}
				now = now.Add(tc.advance)
			} else {
				blocked := sendWatchlistRequest(h, tokens[817], req)
				if blocked.Code != http.StatusConflict || fixture.counts(817)["add-to-list"] != callsAfterFailure["add-to-list"] {
					t.Fatalf("ambiguous retry without verification = %d %s; counts=%v", blocked.Code, blocked.Body.String(), fixture.counts(817))
				}
			}
			verify := req
			verify.Action = "verify"
			verified := sendWatchlistRequest(h, tokens[817], verify)
			if verified.Code != http.StatusOK || json.Unmarshal(verified.Body.Bytes(), &decoded) != nil || decoded.State != "uncertain" || !decoded.CanRetry {
				t.Fatalf("fresh verification = %d %#v %s", verified.Code, decoded, verified.Body.String())
			}
			retried := sendWatchlistRequest(h, tokens[817], req)
			if retried.Code != http.StatusOK || json.Unmarshal(retried.Body.Bytes(), &decoded) != nil || decoded.State != "accepted" {
				t.Fatalf("retry after fresh verification = %d %#v %s", retried.Code, decoded, retried.Body.String())
			}
			if got := fixture.counts(817)["add-to-list"]; got != 2 {
				t.Fatalf("provider writes=%d, want failed ambiguous/limited write plus one fresh retry", got)
			}
		})
	}
}

func seedRetryableWatchlistOperation(t *testing.T, db interface {
	Exec(string, ...any) (sql.Result, error)
}, userID, itemID int64) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := db.Exec(`INSERT INTO public.simkl_watchlist_operations(id,simkl_user_id,media_type,simkl_item_id,requested_status,expected_status,state,verified_unset_at) VALUES($1,$2,'show',$3,'plantowatch','watching','retryable',now()-interval '1 minute')`, id, userID, itemID)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

type watchlistRequestBody struct {
	OperationID    string  `json:"operation_id"`
	Action         string  `json:"action"`
	Type           string  `json:"type"`
	ID             string  `json:"id"`
	Status         string  `json:"status"`
	ExpectedStatus *string `json:"expected_status,omitempty"`
}

func sendWatchlistRequest(h *Handler, token string, body watchlistRequestBody) *httptest.ResponseRecorder {
	payload, _ := json.Marshal(body)
	r := httptest.NewRequest(http.MethodPost, "/api/v1/watchlist/operations", bytes.NewReader(payload))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.WatchlistOperation(w, r)
	return w
}

func stringPointer(value string) *string { return &value }
