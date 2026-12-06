//go:build integration

package auth

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRecommendationOutcomesRequireOnePriorTypedSoloCardPostgres(t *testing.T) {
	if testing.Short() || testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	owner := int64(1771)
	fixture := newLibraryFixture(t)
	libraryTestHandler(t, db, fixture, owner, owner+1)
	created := time.Now().UTC().Add(-time.Hour)
	expires := created.Add(30 * 24 * time.Hour)
	first := addOutcomeTestCard(t, db, owner, "discover", "{}", "movie", 111, created, expires)
	watchAt := created.Add(time.Minute)
	ratingAt := created.Add(2 * time.Minute)
	items := []libraryItem{{ID: "111", Type: "movie", LastWatchedAt: &watchAt}}
	rating := 8
	ratings := []libraryItem{{ID: "111", Type: "movie", UserRating: &rating, ratingPresent: true, UserRatedAt: &ratingAt}}
	apply := func() {
		t.Helper()
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if err := applyRecommendationOutcomes(context.Background(), tx, owner, items, ratings, nil, created.Add(-time.Minute), time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	apply()
	apply() // projection replay is idempotent
	assertOutcomeCount(t, db, owner, 1, "watched")
	assertOutcomeCount(t, db, owner, 1, "rating")
	var band string
	if err := db.QueryRow(`SELECT rating_band FROM public.simkl_recommendation_outcomes WHERE simkl_user_id=$1 AND candidate_impression_id=$2 AND outcome_kind='rating'`, owner, first).Scan(&band); err != nil || band != "positive" {
		t.Fatalf("stored rating band=%q err=%v", band, err)
	}

	// Revisions replace the one current category, and provider rating removal
	// clears it while the historical watched outcome remains.
	negative := 3
	ratings[0].UserRating = &negative
	ratingAt = ratingAt.Add(time.Second)
	ratings[0].UserRatedAt = &ratingAt
	tx, _ := db.Begin()
	if err := applyRecommendationOutcomes(context.Background(), tx, owner, nil, ratings, nil, created.Add(-time.Minute), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT rating_band FROM public.simkl_recommendation_outcomes WHERE simkl_user_id=$1 AND candidate_impression_id=$2 AND outcome_kind='rating'`, owner, first).Scan(&band); err != nil || band != "negative" {
		t.Fatalf("revised rating band=%q err=%v", band, err)
	}
	ratings[0].UserRating = nil
	tx, _ = db.Begin()
	if err := applyRecommendationOutcomes(context.Background(), tx, owner, nil, ratings, nil, created.Add(-time.Minute), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	assertOutcomeCount(t, db, owner, 0, "rating")
	assertOutcomeCount(t, db, owner, 1, "watched")
	metrics, err := (&Handler{db: db}).RecommendationOutcomeMetrics(context.Background())
	if err != nil || metrics.ActiveCards != 1 || metrics.Watched != 1 || metrics.RatingPositive != 0 || metrics.RatingNegative != 0 {
		t.Fatalf("privacy-safe aggregates = %#v, %v", metrics, err)
	}
	positiveAt := ratingAt.Add(time.Second)
	ratings[0].UserRatedAt, ratings[0].UserRating = &positiveAt, &rating
	tx, _ = db.Begin()
	if err := applyRecommendationOutcomes(context.Background(), tx, owner, nil, ratings, nil, created.Add(-time.Minute), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	// A duplicate candidate, group pick, Tonight pick, another owner, or card
	// created after the provider event must never receive an attribution.
	second := addOutcomeTestCard(t, db, owner, "discover", "{}", "movie", 111, created.Add(time.Second), expires)
	negativeAt := created.Add(3 * time.Minute)
	ratings[0].UserRatedAt, ratings[0].UserRating = &negativeAt, &negative
	tx, _ = db.Begin()
	if err := applyRecommendationOutcomes(context.Background(), tx, owner, nil, ratings, nil, created.Add(-time.Minute), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	assertOutcomeCount(t, db, owner, 0, "rating") // ambiguous revision clears stale current rating attribution
	addOutcomeTestCard(t, db, owner, "tonight", `{"together":true}`, "movie", 112, created, expires)
	addOutcomeTestCard(t, db, owner, "tonight", `{"together":true}`, "movie", 113, created, expires)
	addOutcomeTestCard(t, db, owner+1, "discover", "{}", "movie", 114, created, expires)
	addOutcomeTestCard(t, db, owner, "discover", "{}", "movie", 115, watchAt.Add(time.Second), expires)
	items = append(items, libraryItem{ID: "112", Type: "movie", LastWatchedAt: &watchAt}, libraryItem{ID: "113", Type: "movie", LastWatchedAt: &watchAt}, libraryItem{ID: "114", Type: "movie", LastWatchedAt: &watchAt}, libraryItem{ID: "115", Type: "movie", LastWatchedAt: &watchAt})
	tx, _ = db.Begin()
	if err := applyRecommendationOutcomes(context.Background(), tx, owner, items[1:], nil, nil, created.Add(-time.Minute), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	assertOutcomeCount(t, db, owner, 1, "watched")
	assertOutcomeCount(t, db, owner, 0, "rating")
	if _, err := db.Exec(`DELETE FROM public.simkl_tonight_impression_cards WHERE simkl_user_id=$1 AND id=$2`, owner, second); err != nil {
		t.Fatal(err)
	}
	assertOutcomeCount(t, db, owner, 1, "watched")
}

func addOutcomeTestCard(t *testing.T, db *sql.DB, owner int64, source, controls, media string, item int64, created, expires time.Time) uuid.UUID {
	t.Helper()
	parentID, cardID, requestID := uuid.New(), uuid.New(), uuid.New()
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impressions(id,simkl_user_id,admin_user_id,member_user_id,request_id,request_fingerprint,controls,response,taste_profile_used,source,created_at,expires_at) VALUES($1,$2,NULL,$2,$3,decode(repeat('ab',32),'hex'),$4::jsonb,'{}',false,$5,$6,$7)`, parentID, owner, requestID, controls, source, created, expires); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO public.simkl_tonight_impression_cards(id,simkl_user_id,impression_id,media_type,simkl_item_id,position,card) VALUES($1,$2,$3,$4,$5,0,'{}')`, cardID, owner, parentID, media, item); err != nil {
		t.Fatal(err)
	}
	return cardID
}

func assertOutcomeCount(t *testing.T, db *sql.DB, owner int64, want int, kind string) {
	t.Helper()
	var got int
	if err := db.QueryRow(`SELECT count(*) FROM public.simkl_recommendation_outcomes WHERE simkl_user_id=$1 AND outcome_kind=$2`, owner, kind).Scan(&got); err != nil || got != want {
		t.Fatalf("outcome count owner=%d kind=%s got=%d err=%v want=%d", owner, kind, got, err, want)
	}
}
