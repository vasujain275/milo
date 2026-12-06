//go:build integration

package auth

import (
	"database/sql"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestLibraryRatingsDeltaIsScopedAndAtomicPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	activity := "2026-01-01T00:00:00Z"
	expectedDateFrom := activity
	ratedAt := ""
	rating := any(nil)
	userRatedAt := ""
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
			writeFlowJSON(w, http.StatusOK, map[string]any{"shows": []any{map[string]any{"show": map[string]any{"title": "Original title", "ids": map[string]int64{"simkl": 84101}}, "status": "watching", "user_rating": 8}}})
		case "/sync/all-items/movies", "/sync/all-items/anime":
			writeFlowJSON(w, http.StatusOK, map[string]any{strings.TrimPrefix(r.URL.Path, "/sync/all-items/"): []any{}})
		case "/sync/ratings":
			if r.URL.Query().Get("date_from") != expectedDateFrom {
				t.Errorf("ratings date_from = %q; want saved cursor %q", r.URL.Query().Get("date_from"), expectedDateFrom)
			}
			if failRatings {
				failRatings = false
				writeFlowJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "fixture_failure"})
				return
			}
			writeFlowJSON(w, http.StatusOK, map[string]any{"shows": []any{map[string]any{"show": map[string]any{"title": "Should not replace title", "ids": map[string]int64{"simkl": 84101}}, "status": "completed", "user_rating": rating, "user_rated_at": userRatedAt}}, "movies": []any{}, "anime": []any{}})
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
	expectedDateFrom = afterSuccess.Time.UTC().Format(time.RFC3339Nano)

	// A subsequent real ratings delta carries a per-title event timestamp.
	// Link it only to the exact typed card shown before that event.
	parentID, cardID := uuid.New(), uuid.New()
	eventNow := time.Now().UTC()
	shownAt, expiry := eventNow.Add(-10*time.Minute), eventNow.Add(31*24*time.Hour)
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions(id,simkl_user_id,member_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,source,created_at,expires_at) VALUES($1,841,841,$2,decode(repeat('ab',32),'hex'),'{}','{}',false,'discover',$3,$4)`, parentID, uuid.New(), shownAt, expiry); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES($1,841,$2,'show',84101,0,'{}')`, cardID, parentID); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(time.Hour)
	h.now = func() time.Time { return clock }
	activity = eventNow.Add(time.Minute).Format(time.RFC3339Nano)
	ratedAt = activity
	rating = 9
	userRatedAt = eventNow.Add(-5 * time.Minute).Format(time.RFC3339Nano)
	positive := libraryRequest(h, http.MethodPost, "/api/v1/library/refresh", tokens[841])
	if positive.Code != http.StatusOK {
		t.Fatalf("timestamped ratings delta = %d %s", positive.Code, positive.Body.String())
	}
	var band string
	if err := db.QueryRow(`SELECT rating_band FROM public.simkl_recommendation_outcomes WHERE simkl_user_id=841 AND candidate_impression_id=$1 AND outcome_kind='rating'`, cardID).Scan(&band); err != nil || band != "positive" {
		t.Fatalf("linked timestamped rating band=%q err=%v", band, err)
	}
}
