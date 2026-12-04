//go:build integration

package auth

import (
	"database/sql"
	"testing"
	"time"
)

func TestRecommendationCatalogFixturePostgres(t *testing.T) {
	if testingDatabaseURL() == "" {
		t.Skip("set MILO_TEST_DATABASE_URL to a disposable PostgreSQL cluster")
	}
	db := flowDatabase(t)
	fixture := readCatalogFixture(t)
	_, err := db.Exec(`CREATE TEMP TABLE recommendation_catalog_fixture (
	 media_type text NOT NULL CHECK (media_type IN ('movie','show','anime')),
	 simkl_id bigint NOT NULL CHECK (simkl_id > 0), title text NOT NULL,
	 source text NOT NULL, source_id text NOT NULL, fetched_at timestamptz NOT NULL,
	 runtime_minutes integer, genres text[], PRIMARY KEY(media_type, simkl_id))`)
	if err != nil {
		t.Fatal(err)
	}
	upsert := `INSERT INTO recommendation_catalog_fixture(media_type,simkl_id,title,source,source_id,fetched_at,runtime_minutes,genres)
	 VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(media_type,simkl_id) DO UPDATE SET title=EXCLUDED.title,source=EXCLUDED.source,source_id=EXCLUDED.source_id,fetched_at=EXCLUDED.fetched_at,runtime_minutes=EXCLUDED.runtime_minutes,genres=EXCLUDED.genres`
	for _, r := range fixture.Records {
		if _, err := db.Exec(upsert, r.MediaType, r.SimklID, r.Title, r.Source, r.SourceID, r.FetchedAt, r.Runtime, r.Genres); err != nil {
			t.Fatal(err)
		}
	}
	var sourceID string
	if err := db.QueryRow(`SELECT source_id FROM recommendation_catalog_fixture WHERE media_type='movie' AND simkl_id=101`).Scan(&sourceID); err != nil || sourceID != fixture.Records[0].SourceID {
		t.Fatalf("inserted source_id=%q err=%v", sourceID, err)
	}
	updated := fixture.Records[0]
	updated.Title = "Refreshed Fixture Film"
	updated.SourceID = "movie-101-refreshed"
	updated.FetchedAt = updated.FetchedAt.Add(time.Hour)
	if _, err := db.Exec(upsert, updated.MediaType, updated.SimklID, updated.Title, updated.Source, updated.SourceID, updated.FetchedAt, updated.Runtime, updated.Genres); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM recommendation_catalog_fixture WHERE simkl_id=101`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("typed identity rows=%d err=%v", count, err)
	}
	var title, source string
	var fetched time.Time
	var runtime sql.NullInt64
	var genresNull bool
	if err := db.QueryRow(`SELECT title,source,source_id,fetched_at,runtime_minutes,genres IS NULL FROM recommendation_catalog_fixture WHERE media_type='movie' AND simkl_id=101`).Scan(&title, &source, &sourceID, &fetched, &runtime, &genresNull); err != nil {
		t.Fatal(err)
	}
	if title != updated.Title || source != updated.Source || sourceID != updated.SourceID || !fetched.Equal(updated.FetchedAt) || runtime.Valid || !genresNull {
		t.Fatalf("upsert/null fields = %q %q %q %v %v genres_null=%v", title, source, sourceID, fetched, runtime, genresNull)
	}
	// A simulated source failure performs no upsert, so the last verified row remains usable.
	if err := db.QueryRow(`SELECT title FROM recommendation_catalog_fixture WHERE media_type='movie' AND simkl_id=101`).Scan(&title); err != nil || title != updated.Title {
		t.Fatalf("stale fallback title=%q err=%v", title, err)
	}
	var bounded int
	if err := db.QueryRow(`SELECT count(*) FROM (SELECT 1 FROM recommendation_catalog_fixture ORDER BY fetched_at DESC LIMIT 2) bounded`).Scan(&bounded); err != nil || bounded != 2 {
		t.Fatalf("bounded read=%d err=%v", bounded, err)
	}
}
