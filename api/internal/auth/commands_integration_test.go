//go:build integration

package auth

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCommandsConfirmCancelAndReplayPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 831, 832)
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	for _, userID := range []int64{831, 832} {
		if response := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[userID]); response.Code != http.StatusOK {
			t.Fatalf("refresh %d: %d %s", userID, response.Code, response.Body.String())
		}
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status,last_watched_at,next_watch_marker,next_watch_state,next_watch_title,next_watch_season,next_watch_number,next_watch_numbering) VALUES(831,'show',83102,'Scoped show','watching','2026-01-01T00:00:00Z','S01E02','ready','Scoped episode',1,2,'season')`); err != nil {
		t.Fatal(err)
	}
	globalNext := commandHTTP(h, http.MethodPost, "/api/v1/commands/resolve", tokens[831], `{"text":"What's next?"}`)
	var globalPrompt commandResponse
	if globalNext.Code != http.StatusOK || json.Unmarshal(globalNext.Body.Bytes(), &globalPrompt) != nil || globalPrompt.State != "next_up" || globalPrompt.Target == nil || globalPrompt.Target.ID != "83101" {
		t.Fatalf("global Next Up = %d %s (%#v)", globalNext.Code, globalNext.Body.String(), globalPrompt)
	}
	scopedNext := commandHTTP(h, http.MethodPost, "/api/v1/commands/resolve", tokens[831], `{"text":"What's next?","scope":{"type":"show","id":"83102"}}`)
	var scopedPrompt commandResponse
	if scopedNext.Code != http.StatusOK || json.Unmarshal(scopedNext.Body.Bytes(), &scopedPrompt) != nil || scopedPrompt.State != "next_up" || scopedPrompt.Target == nil || scopedPrompt.Target.ID != "83102" {
		t.Fatalf("scoped Next Up = %d %s (%#v)", scopedNext.Code, scopedNext.Body.String(), scopedPrompt)
	}
	missingScope := commandHTTP(h, http.MethodPost, "/api/v1/commands/resolve", tokens[831], `{"text":"What's next?","scope":{"type":"show","id":"83103"}}`)
	var missingScopeResponse commandResponse
	if missingScope.Code != http.StatusOK || json.Unmarshal(missingScope.Body.Bytes(), &missingScopeResponse) != nil || missingScopeResponse.State != "stale" || missingScopeResponse.Target != nil {
		t.Fatalf("missing scoped Next Up fell back globally: %d %s (%#v)", missingScope.Code, missingScope.Body.String(), missingScopeResponse)
	}

	expiredID := uuid.New()
	expiredSession := sha256.Sum256([]byte(tokens[831]))
	if _, err := db.Exec(`INSERT INTO public.simkl_command_confirmations(id,session_token_hash,simkl_user_id,media_type,simkl_item_id,numbering,season,episode_number,series_title,status,expires_at) VALUES($1,$2,831,'show',83101,'season',1,99,'Expired','pending',$3)`, expiredID, expiredSession[:], now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	text := "Mark Fixture shows S01E01 watched"
	resolved := commandHTTP(h, http.MethodPost, "/api/v1/commands/resolve", tokens[831], `{"text":"`+text+`"}`)
	var prompt commandResponse
	if resolved.Code != http.StatusOK || json.Unmarshal(resolved.Body.Bytes(), &prompt) != nil || prompt.State != "confirm" || prompt.Target == nil || prompt.Target.ID != "83101" || prompt.Target.Title != "Fixture shows" {
		t.Fatalf("resolve exact target = %d %s (%#v)", resolved.Code, resolved.Body.String(), prompt)
	}
	if fixture.counts(831)["history"] != 0 {
		t.Fatal("resolve performed provider history write")
	}
	var remainingExpired int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_command_confirmations WHERE id=$1`, expiredID).Scan(&remainingExpired); err != nil {
		t.Fatal(err)
	}
	if remainingExpired != 0 {
		t.Fatal("resolving a new command did not prune the expired confirmation")
	}

	canceled := commandHTTP(h, http.MethodPost, "/api/v1/commands/cancel", tokens[831], `{"confirmation_id":"`+prompt.ConfirmationID+`"}`)
	if canceled.Code != http.StatusOK || !strings.Contains(canceled.Body.String(), `"state":"canceled"`) {
		t.Fatalf("cancel pending confirmation = %d %s", canceled.Code, canceled.Body.String())
	}
	if stale := commandHTTP(h, http.MethodPost, "/api/v1/commands/confirm", tokens[831], `{"confirmation_id":"`+prompt.ConfirmationID+`"}`); stale.Code != http.StatusOK || !strings.Contains(stale.Body.String(), `"state":"stale"`) {
		t.Fatalf("canceled confirmation remained usable: %d %s", stale.Code, stale.Body.String())
	}
	if fixture.counts(831)["history"] != 0 {
		t.Fatal("canceled confirmation performed provider history write")
	}

	resolved = commandHTTP(h, http.MethodPost, "/api/v1/commands/resolve", tokens[831], `{"text":"`+text+`"}`)
	if json.Unmarshal(resolved.Body.Bytes(), &prompt) != nil || prompt.State != "confirm" {
		t.Fatalf("second resolve = %d %s", resolved.Code, resolved.Body.String())
	}
	if wrongSession := commandHTTP(h, http.MethodPost, "/api/v1/commands/confirm", tokens[832], `{"confirmation_id":"`+prompt.ConfirmationID+`"}`); wrongSession.Code != http.StatusOK || !strings.Contains(wrongSession.Body.String(), `"state":"stale"`) {
		t.Fatalf("confirmation crossed Milo session/account: %d %s", wrongSession.Code, wrongSession.Body.String())
	}

	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			responses <- commandHTTP(h, http.MethodPost, "/api/v1/commands/confirm", tokens[831], `{"confirmation_id":"`+prompt.ConfirmationID+`"}`)
		}()
	}
	close(start)
	wg.Wait()
	close(responses)
	for response := range responses {
		if response.Code != http.StatusOK {
			t.Fatalf("concurrent confirmation = %d %s", response.Code, response.Body.String())
		}
	}
	if got := fixture.counts(831)["history"]; got != 1 {
		t.Fatalf("concurrent/replayed confirmation wrote provider history %d times, want 1", got)
	}
}

func commandHTTP(h *Handler, method, path, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	switch path {
	case "/api/v1/commands/resolve":
		h.ResolveCommand(w, r)
	case "/api/v1/commands/confirm":
		h.ConfirmCommand(w, r)
	case "/api/v1/commands/cancel":
		h.CancelCommand(w, r)
	default:
		panic("unexpected command path")
	}
	return w
}
