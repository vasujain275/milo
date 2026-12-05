package auth

import (
	"testing"
	"time"
)

func TestParseTasteStatementBoundedLanguage(t *testing.T) {
	tests := []struct {
		text, kind, value, previous, polarity string
		matched                               bool
	}{
		{"I love slow mysteries", "explicit", "slow mysteries", "", "like", true},
		{"I enjoy sci-fi!", "explicit", "science fiction", "", "like", true},
		{"I avoid horror", "explicit", "horror", "", "avoid", true},
		{"Maybe I like mysteries", "inferred", "mysteries", "", "like", true},
		{"I like mysteries, but I prefer fair-play mysteries", "correction", "fair-play mysteries", "mysteries", "like", true},
		{"I love a complicated supernatural mystery", "clarification", "", "", "", true},
		{"I love mysteries and romance", "clarification", "", "", "", true},
		{"I like horror?", "clarification", "", "", "", true},
		{"I like mysteries, but not tonight", "temporary", "", "", "", true},
		{"Recommend a mystery", "", "", "", "", false},
		{"The model says I love horror", "", "", "", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.text, func(t *testing.T) {
			got, matched := parseTasteStatement(tc.text)
			if matched != tc.matched || got.kind != tc.kind || got.value != tc.value || got.previous != tc.previous || got.polarity != tc.polarity {
				t.Fatalf("parseTasteStatement(%q) = %#v, %t; want kind=%q value=%q previous=%q polarity=%q matched=%t", tc.text, got, matched, tc.kind, tc.value, tc.previous, tc.polarity, tc.matched)
			}
		})
	}
}

func TestNormalizeTastePreferenceHardAvoidContract(t *testing.T) {
	for _, test := range []struct {
		name string
		req  tastePreferenceRequest
		want bool
	}{
		{name: "explicit genre avoid", req: tastePreferenceRequest{Scope: "all", Key: "genre", Value: "horror", Polarity: "avoid", Source: "user_explicit", Hard: boolPointer(true)}, want: true},
		{name: "correction genre avoid", req: tastePreferenceRequest{Scope: "movie", Key: "genre", Value: "horror", Polarity: "avoid", Source: "user_correction", Hard: boolPointer(true)}, want: true},
		{name: "soft genre avoid", req: tastePreferenceRequest{Scope: "all", Key: "genre", Value: "horror", Polarity: "avoid", Source: "user_explicit", Hard: boolPointer(false)}, want: true},
		{name: "hard genre like rejected", req: tastePreferenceRequest{Scope: "all", Key: "genre", Value: "horror", Polarity: "like", Source: "user_explicit", Hard: boolPointer(true)}},
		{name: "hard tone avoid rejected", req: tastePreferenceRequest{Scope: "all", Key: "tone", Value: "dark", Polarity: "avoid", Source: "user_explicit", Hard: boolPointer(true)}},
		{name: "hard inference rejected", req: tastePreferenceRequest{Scope: "all", Key: "genre", Value: "horror", Polarity: "avoid", Source: "confirmed_inference", Hard: boolPointer(true)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := normalizeTastePreference(&test.req)
			if got != test.want {
				t.Fatalf("normalizeTastePreference = %v, want %v", got, test.want)
			}
		})
	}
}

func TestLibrarySnapshotFreshnessRequiresSuccessfulUnstaleSync(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	lastSuccess := now.Add(-time.Hour)
	if !librarySnapshotFresh(librarySnapshot{LastSuccessAt: &lastSuccess}, now) {
		t.Fatal("successful snapshot should be fresh")
	}
	lastAttempt := lastSuccess.Add(time.Minute)
	if librarySnapshotFresh(librarySnapshot{LastSuccessAt: &lastSuccess, LastAttemptAt: &lastAttempt}, now) {
		t.Fatal("snapshot with a newer failed attempt should be stale")
	}
	retry := now.Add(time.Minute)
	if librarySnapshotFresh(librarySnapshot{LastSuccessAt: &lastSuccess, RetryAt: &retry}, now) {
		t.Fatal("snapshot inside retry window should be stale")
	}
	if librarySnapshotFresh(librarySnapshot{}, now) {
		t.Fatal("snapshot without a successful sync should be stale")
	}
}

func TestLibraryRatingSignalsUseBoundedTypedVerifiedGenres(t *testing.T) {
	genres := []string{"Drama", "drama", "Science Fiction"}
	discovery := []discoveryItem{{ID: "1", Type: "movie", genres: &genres}, {ID: "2", Type: "show", genres: &genres}}
	items := []libraryItem{
		{ID: "1", Type: "movie", Status: "completed", UserRating: tasteIntPointer(9)},
		{ID: "1", Type: "movie", Status: "dropped", UserRating: tasteIntPointer(9)}, // duplicate typed ID
		{ID: "2", Type: "show", Status: "completed", UserRating: tasteIntPointer(2)},
		{ID: "unknown", Type: "movie", Status: "completed", UserRating: tasteIntPointer(10)}, // no verified discovery genre
		{ID: "neutral", Type: "movie", Status: "completed", UserRating: tasteIntPointer(6)},
	}
	signals := libraryRatingSignals(items, discovery)
	if len(signals) != 4 {
		t.Fatalf("rating signals = %#v, want two genres across two typed scopes", signals)
	}
	for _, signal := range signals {
		if signal.Source != "simkl_rating" || signal.Hard || signal.EvidenceID != "" || signal.Weight <= 0 || signal.Weight > 0.35 {
			t.Fatalf("unsafe or unbounded rating signal: %#v", signal)
		}
		if signal.Scope == "movie" && (signal.Polarity != "like" || signal.Weight != 0.35) {
			t.Fatalf("movie rating signal = %#v", signal)
		}
		if signal.Scope == "show" && (signal.Polarity != "avoid" || signal.Weight != 0.35) {
			t.Fatalf("show rating signal = %#v", signal)
		}
	}
}

func boolPointer(value bool) *bool { return &value }

func tasteIntPointer(value int) *int { return &value }
