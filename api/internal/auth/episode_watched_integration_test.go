//go:build integration

package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestWatchedEpisodePostgres(t *testing.T) {
	if testing.Short() || strings.TrimSpace(os.Getenv("MILO_TEST_DATABASE_URL")) == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 807)
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	if response := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[807]); response.Code != http.StatusOK {
		t.Fatalf("seed refresh status=%d body=%s", response.Code, response.Body.String())
	}
	target := `{"type":"show","id":"80701","numbering":"season","season":1,"number":1,"action":"submit"}`
	fixture.failNext("history", 807, http.StatusBadGateway)
	failedWrite := watchedEpisodeRequestRecorder(h, tokens[807], target)
	var result watchedEpisodeResponse
	if failedWrite.Code != http.StatusOK || json.Unmarshal(failedWrite.Body.Bytes(), &result) != nil || result.State != "uncertain" || result.RetryAt == nil || !result.CanVerify {
		t.Fatalf("ambiguous write result=%d %s", failedWrite.Code, failedWrite.Body.String())
	}
	count := fixture.counts(807)["history"]
	verifyBody := strings.Replace(target, `"action":"submit"`, `"action":"verify"`, 1)
	blockedVerify := watchedEpisodeRequestRecorder(h, tokens[807], verifyBody)
	if blockedVerify.Code != http.StatusOK || fixture.counts(807)["all-items/shows"] != 1 {
		t.Fatalf("verify ignored provider cooldown: status=%d counts=%#v body=%s", blockedVerify.Code, fixture.counts(807), blockedVerify.Body.String())
	}
	now = now.Add(31 * time.Second)
	negative := watchedEpisodeRequestRecorder(h, tokens[807], verifyBody)
	if negative.Code != http.StatusOK || json.Unmarshal(negative.Body.Bytes(), &result) != nil || result.State != "uncertain" || !result.CanRetry {
		t.Fatalf("explicit unwatched evidence result=%d %s", negative.Code, negative.Body.String())
	}
	if _, err := db.Exec(`UPDATE public.simkl_library_items SET next_watch_state='unsupported' WHERE simkl_user_id=807 AND simkl_item_id=80701`); err != nil {
		t.Fatal(err)
	}
	recoveredAfterAdvance := watchedEpisodeRequestRecorder(h, tokens[807], verifyBody)
	if recoveredAfterAdvance.Code != http.StatusOK || json.Unmarshal(recoveredAfterAdvance.Body.Bytes(), &result) != nil || result.State != "uncertain" {
		t.Fatalf("saved operation did not verify after projection advanced: %d %s", recoveredAfterAdvance.Code, recoveredAfterAdvance.Body.String())
	}
	retryBody := strings.Replace(target, `"action":"submit"`, `"action":"retry"`, 1)
	staleRetry := watchedEpisodeRequestRecorder(h, tokens[807], retryBody)
	if staleRetry.Code != http.StatusOK || json.Unmarshal(staleRetry.Body.Bytes(), &result) != nil || result.State != "rejected" || result.Reason != "stale_target" || fixture.counts(807)["history"] != count {
		t.Fatalf("stale retry was not rejected before provider write: %d %#v %s", staleRetry.Code, fixture.counts(807), staleRetry.Body.String())
	}
	if _, err := db.Exec(`UPDATE public.simkl_library_items SET next_watch_state='ready' WHERE simkl_user_id=807 AND simkl_item_id=80701`); err != nil {
		t.Fatal(err)
	}
	retried := watchedEpisodeRequestRecorder(h, tokens[807], retryBody)
	if retried.Code != http.StatusOK || json.Unmarshal(retried.Body.Bytes(), &result) != nil || result.State != "accepted" || !result.CanVerify {
		t.Fatalf("retry did not submit the exact saved target: %d %s", retried.Code, retried.Body.String())
	}
	verified := watchedEpisodeRequestRecorder(h, tokens[807], verifyBody)
	if verified.Code != http.StatusOK || json.Unmarshal(verified.Body.Bytes(), &result) != nil || result.State != "already_watched" || result.CanVerify {
		t.Fatalf("watched readback result=%d %s", verified.Code, verified.Body.String())
	}
	var dirty bool
	if err := db.QueryRow(`SELECT projection_dirty FROM public.simkl_library_sync WHERE simkl_user_id=807`).Scan(&dirty); err != nil || !dirty {
		t.Fatalf("verified write did not dirty library projection: dirty=%t err=%v", dirty, err)
	}
	if got := fixture.counts(807)["history"]; got != count+1 {
		t.Fatalf("history requests=%d; want failed attempt plus one explicit retry (%d)", got, count+1)
	}
}

func watchedEpisodeRequestRecorder(h *Handler, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/episodes/watched", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.WatchEpisode(w, r)
	return w
}

func TestWatchedEpisodeConcurrentAndRestartPostgres(t *testing.T) {
	if testing.Short() || strings.TrimSpace(os.Getenv("MILO_TEST_DATABASE_URL")) == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 809, 810)
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	for _, id := range []int64{809, 810} {
		if response := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[id]); response.Code != http.StatusOK {
			t.Fatalf("seed refresh for %d: status=%d body=%s", id, response.Code, response.Body.String())
		}
	}
	concurrentTarget := `{"type":"show","id":"80901","numbering":"season","season":1,"number":1,"action":"submit"}`
	fixture.delayNext("history", 809, 150*time.Millisecond)
	other, err := NewHandler(db, Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32)})
	if err != nil {
		t.Fatal(err)
	}
	other.provider.client = fixture.server.Client()
	other.provider.endpoints.settings = fixture.server.URL + "/users/settings"
	other.provider.apiBase = fixture.server.URL
	other.now = func() time.Time { return now }
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	var requests sync.WaitGroup
	for _, handler := range []*Handler{h, other} {
		requests.Add(1)
		go func(handler *Handler) {
			defer requests.Done()
			<-start
			responses <- watchedEpisodeRequestRecorder(handler, tokens[809], concurrentTarget)
		}(handler)
	}
	close(start)
	requests.Wait()
	close(responses)
	for response := range responses {
		if response.Code != http.StatusOK {
			t.Fatalf("concurrent operation status=%d body=%s", response.Code, response.Body.String())
		}
	}
	if got := fixture.counts(809)["history"]; got != 1 {
		t.Fatalf("overlapping same-target requests wrote history %d times, want 1", got)
	}

	restartTarget := `{"type":"show","id":"81001","numbering":"season","season":1,"number":1,"action":"submit"}`
	fixture.mu.Lock()
	fixture.historyApplyThenFail[810] = http.StatusBadGateway
	fixture.mu.Unlock()
	ambiguous := watchedEpisodeRequestRecorder(h, tokens[810], restartTarget)
	var result watchedEpisodeResponse
	if ambiguous.Code != http.StatusOK || json.Unmarshal(ambiguous.Body.Bytes(), &result) != nil || result.State != "uncertain" {
		t.Fatalf("lost response did not persist uncertainty: %d %s", ambiguous.Code, ambiguous.Body.String())
	}
	now = now.Add(31 * time.Second)
	restarted, err := NewHandler(db, Config{ClientID: flowClientID, ClientSecret: flowClientSecret, RedirectURL: flowRedirect, TokenEncryptKey: strings.Repeat("k", 32)})
	if err != nil {
		t.Fatal(err)
	}
	restarted.provider.client = fixture.server.Client()
	restarted.provider.endpoints.settings = fixture.server.URL + "/users/settings"
	restarted.provider.apiBase = fixture.server.URL
	restarted.now = func() time.Time { return now }
	reconciled := watchedEpisodeRequestRecorder(restarted, tokens[810], restartTarget)
	if reconciled.Code != http.StatusOK || json.Unmarshal(reconciled.Body.Bytes(), &result) != nil || result.State != "already_watched" {
		t.Fatalf("new handler did not reconcile persisted write: %d %s", reconciled.Code, reconciled.Body.String())
	}
	if got := fixture.counts(810)["history"]; got != 1 {
		t.Fatalf("restart repeated history write %d times, want 1", got)
	}
	var state string
	if err := db.QueryRow(`SELECT state FROM public.simkl_episode_operations WHERE simkl_user_id=810 AND simkl_item_id=81001`).Scan(&state); err != nil || state != "already_watched" {
		t.Fatalf("restart did not persist verified state %q: %v", state, err)
	}
}
