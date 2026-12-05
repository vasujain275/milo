//go:build integration

package auth

import (
	"database/sql"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestLibraryRatingsDeltaIsScopedAndAtomicPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	activity := "2026-01-01T00:00:00Z"
	ratedAt := ""
	rating := any(8)
	failRatings := false
	initialPulled := false
	fixture := newBoundaryLibraryFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/settings":
			writeFlowJSON(w, http.StatusOK, map[string]any{"account": map[string]any{"id": 841, "type": "free"}})
		case "/sync/activities":
			writeFlowJSON(w, http.StatusOK, map[string]any{"all": activity, "tv_shows": map[string]any{"rated_at": ratedAt}, "movies": map[string]any{}, "anime": map[string]any{}})
		case "/sync/all-items/shows":
			if initialPulled {
				writeFlowJSON(w, http.StatusOK, map[string]any{"shows": []any{}})
				return
			}
			initialPulled = true
			writeFlowJSON(w, http.StatusOK, map[string]any{"shows": []any{map[string]any{"show": map[string]any{"title": "Original title", "ids": map[string]int64{"simkl": 84101}}, "status": "watching", "user_rating": rating}}})
		case "/sync/all-items/movies", "/sync/all-items/anime":
			writeFlowJSON(w, http.StatusOK, map[string]any{strings.TrimPrefix(r.URL.Path, "/sync/all-items/"): []any{}})
		case "/sync/ratings":
			if r.URL.Query().Get("date_from") != "2026-01-01T00:00:00Z" {
				t.Errorf("ratings date_from = %q; want saved all cursor", r.URL.Query().Get("date_from"))
			}
			if failRatings {
				failRatings = false
				writeFlowJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "fixture_failure"})
				return
			}
			writeFlowJSON(w, http.StatusOK, map[string]any{"shows": []any{map[string]any{"show": map[string]any{"title": "Should not replace title", "ids": map[string]int64{"simkl": 84101}}, "status": "completed", "user_rating": nil}}, "movies": []any{}, "anime": []any{}})
		default:
			http.NotFound(w, r)
		}
	})
	h, tokens := libraryTestHandler(t, db, fixture, 841)
	clock := time.Now()
	h.now = func() time.Time { return clock }
	first := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[841])
	if first.Code != http.StatusOK {
		t.Fatalf("initial library sync = %d %s", first.Code, first.Body.String())
	}
	var cursor sql.NullTime
	if err := db.QueryRow(`SELECT activity_cursor FROM public.simkl_library_sync WHERE simkl_user_id=841`).Scan(&cursor); err != nil || !cursor.Valid {
		t.Fatalf("initial all cursor = %#v, err=%v", cursor, err)
	}
	var storedRating sql.NullInt64
	if err := db.QueryRow(`SELECT user_rating FROM public.simkl_library_items WHERE simkl_user_id=841 AND simkl_item_id=84101`).Scan(&storedRating); err != nil || !storedRating.Valid || storedRating.Int64 != 8 {
		t.Fatalf("initial rating = %#v, err=%v", storedRating, err)
	}

	activity = "2026-01-02T00:00:00Z"
	ratedAt = activity
	failRatings = true
	failed := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[841])
	if failed.Code != http.StatusServiceUnavailable {
		t.Fatalf("failed ratings sync = %d %s", failed.Code, failed.Body.String())
	}
	var afterFailure sql.NullTime
	if err := db.QueryRow(`SELECT activity_cursor FROM public.simkl_library_sync WHERE simkl_user_id=841`).Scan(&afterFailure); err != nil || !afterFailure.Valid || !afterFailure.Time.Equal(cursor.Time) {
		t.Fatalf("failed ratings sync advanced cursor: before=%#v after=%#v err=%v", cursor, afterFailure, err)
	}
	if err := db.QueryRow(`SELECT user_rating FROM public.simkl_library_items WHERE simkl_user_id=841 AND simkl_item_id=84101`).Scan(&storedRating); err != nil || !storedRating.Valid || storedRating.Int64 != 8 {
		t.Fatalf("failed ratings sync changed rating: %#v err=%v", storedRating, err)
	}

	clock = clock.Add(time.Minute)
	retried := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[841])
	if retried.Code != http.StatusOK {
		t.Fatalf("ratings retry = %d %s", retried.Code, retried.Body.String())
	}
	var title, status string
	if err := db.QueryRow(`SELECT title,status FROM public.simkl_library_items WHERE simkl_user_id=841 AND simkl_item_id=84101`).Scan(&title, &status); err != nil || title != "Original title" || status != "watching" {
		t.Fatalf("rating delta replaced metadata: title=%q status=%q err=%v", title, status, err)
	}
	if err := db.QueryRow(`SELECT user_rating FROM public.simkl_library_items WHERE simkl_user_id=841 AND simkl_item_id=84101`).Scan(&storedRating); err != nil || storedRating.Valid {
		t.Fatalf("explicit null rating was not cleared: %#v err=%v", storedRating, err)
	}
	var afterSuccess sql.NullTime
	if err := db.QueryRow(`SELECT activity_cursor FROM public.simkl_library_sync WHERE simkl_user_id=841`).Scan(&afterSuccess); err != nil || !afterSuccess.Valid || !afterSuccess.Time.After(cursor.Time) {
		t.Fatalf("successful ratings sync did not advance cursor: %#v err=%v", afterSuccess, err)
	}
}
