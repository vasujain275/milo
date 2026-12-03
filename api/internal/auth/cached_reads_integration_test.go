//go:build integration

package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCachedReadsSkipSIMKLValidationAndHonorLocalRevocationPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := newLibraryFixture(t)
	h, tokens := libraryTestHandler(t, db, fixture, 891, 892, 893)
	if _, err := db.Exec(`INSERT INTO public.simkl_library_sync(simkl_user_id,last_success_at,last_attempt_at) VALUES(891,now(),now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_library_items(simkl_user_id,media_type,simkl_item_id,title,status,next_watch_state,next_watch_season,next_watch_number,next_watch_numbering) VALUES(891,'show',89101,'Cached show','watching','no_eligible_episode',NULL,NULL,NULL)`); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	h.now = func() time.Time { return now }
	h.discovery.sections = []discoverySection{{Type: "movie", Items: []discoveryItem{}}}
	h.discovery.updatedAt = now
	h.discovery.fetchedAt = now
	h.discovery.hasSnapshot = true

	reads := []struct {
		name string
		call func(string) *httptest.ResponseRecorder
	}{
		{name: "library", call: func(token string) *httptest.ResponseRecorder {
			return libraryRequest(h, http.MethodGet, "/api/v1/library", token)
		}},
		{name: "next up", call: func(token string) *httptest.ResponseRecorder { return nextUpRequest(h, "/api/v1/next-up", token) }},
		{name: "discovery", call: func(token string) *httptest.ResponseRecorder { return discoveryRequest(h, token) }},
		{name: "recommendations", call: func(token string) *httptest.ResponseRecorder { return recommendationsRequest(h, token) }},
	}
	for _, read := range reads {
		if got := read.call(tokens[891]); got.Code != http.StatusOK {
			t.Fatalf("%s cached read = %d %s", read.name, got.Code, got.Body.String())
		}
	}
	if got := fixture.counts(891); len(got) != 0 {
		t.Fatalf("cached GETs called SIMKL endpoints: %v", got)
	}

	if _, err := db.Exec(`UPDATE public.milo_sessions SET revoked_at=now() WHERE simkl_user_id=891`); err != nil {
		t.Fatal(err)
	}
	for _, read := range reads {
		if got := read.call(tokens[891]); got.Code != http.StatusUnauthorized {
			t.Errorf("signed-out %s cached read = %d %s", read.name, got.Code, got.Body.String())
		}
	}
	if _, err := db.Exec(`UPDATE public.simkl_members SET status='revoked',access_token_ciphertext=NULL,refresh_token_ciphertext=NULL,access_expires_at=NULL,revoked_at=now() WHERE simkl_user_id=892`); err != nil {
		t.Fatal(err)
	}
	for _, read := range reads {
		if got := read.call(tokens[892]); got.Code != http.StatusUnauthorized {
			t.Errorf("revoked-member %s cached read = %d %s", read.name, got.Code, got.Body.String())
		}
	}
	if got := fixture.counts(892); len(got) != 0 {
		t.Fatalf("revoked-member cached GETs called SIMKL endpoints: %v", got)
	}
	if _, err := db.Exec(`UPDATE public.milo_sessions SET expires_at=now()-interval '1 second' WHERE simkl_user_id=893`); err != nil {
		t.Fatal(err)
	}
	for _, read := range reads {
		if got := read.call(tokens[893]); got.Code != http.StatusUnauthorized {
			t.Errorf("expired-session %s cached read = %d %s", read.name, got.Code, got.Body.String())
		}
	}
}
