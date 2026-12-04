package auth

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type catalogFixture struct {
	Records []catalogFixtureRecord `json:"records"`
}
type catalogFixtureRecord struct {
	MediaType string    `json:"media_type"`
	SimklID   string    `json:"simkl_id"`
	Title     string    `json:"title"`
	Source    string    `json:"source"`
	SourceID  string    `json:"source_id"`
	FetchedAt time.Time `json:"fetched_at"`
	Runtime   *int      `json:"runtime_minutes"`
	Genres    []string  `json:"genres"`
}

func readCatalogFixture(t *testing.T) catalogFixture {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "catalog_fixture_v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture catalogFixture
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, record := range fixture.Records {
		if record.Source != "synthetic-v1" || record.MediaType == "" || record.SimklID == "" || record.SourceID == "" || record.FetchedAt.IsZero() {
			t.Fatalf("invalid synthetic record: %#v", record)
		}
	}
	return fixture
}

func TestRecommendationCatalogFixtureTypedIdentity(t *testing.T) {
	fixture := readCatalogFixture(t)
	if len(fixture.Records) != 3 || fixture.Records[0].SimklID != fixture.Records[1].SimklID || fixture.Records[0].MediaType == fixture.Records[1].MediaType {
		t.Fatalf("fixture must include typed ID collision: %#v", fixture.Records)
	}
	if fixture.Records[0].Runtime != nil || fixture.Records[0].Genres != nil {
		t.Fatal("missing metadata must remain null")
	}
}
