package auth

import "testing"

func TestRankCandidatesTasteHardAvoidRequiresExplicitVerifiedScopedGenre(t *testing.T) {
	candidates := []discoveryItem{{ID: "m", Type: "movie"}, {ID: "s", Type: "show"}}
	facts := map[string]verifiedCandidateFacts{
		"movie:m": {Genres: []string{"Mystery"}},
		"show:s":  {Genres: []string{"Mystery"}},
	}
	signal := tasteSignal{Kind: "genre", Value: "mystery", Scope: "movie", Polarity: "avoid", Hard: true, Source: "user_explicit"}
	got := rankCandidates(rankingRequest{Candidates: candidates, Facts: facts, Taste: []tasteSignal{signal}})
	if len(got) != 1 || got[0].Item.ID != "s" {
		t.Fatalf("scoped explicit hard avoid = %#v", got)
	}

	for _, source := range []string{"confirmed_inference", "simkl_rating"} {
		signal.Source = source
		got = rankCandidates(rankingRequest{Candidates: candidates[:1], Facts: facts, Taste: []tasteSignal{signal}})
		if len(got) != 1 {
			t.Fatalf("%s hard avoid filtered a candidate: %#v", source, got)
		}
	}

	got = rankCandidates(rankingRequest{Candidates: candidates[:1], Taste: []tasteSignal{{Kind: "genre", Value: "mystery", Polarity: "avoid", Hard: true, Source: "user_explicit"}}})
	if len(got) != 1 {
		t.Fatalf("hard avoid matched missing metadata: %#v", got)
	}
	got = rankCandidates(rankingRequest{Candidates: candidates[:1], Facts: facts, Taste: []tasteSignal{{Kind: "genre", Value: "slow mysteries", Polarity: "avoid", Hard: true, Source: "user_explicit"}}})
	if len(got) != 1 {
		t.Fatalf("phrase was treated as a verified genre: %#v", got)
	}
}

func TestRankCandidatesTasteAliasesScopesAndCorrectionPrecedence(t *testing.T) {
	candidates := []discoveryItem{{ID: "movie", Type: "movie"}, {ID: "show", Type: "show"}}
	facts := map[string]verifiedCandidateFacts{
		"movie:movie": {Genres: []string{"Science Fiction"}},
		"show:show":   {Genres: []string{"Science Fiction"}},
	}
	signals := []tasteSignal{
		{Kind: "genre", Value: "sci-fi", Scope: "movie", Polarity: "avoid", Hard: true, Source: "user_explicit", EvidenceID: "explicit"},
		{Kind: "genre", Value: "science-fiction", Weight: 1, Scope: "movie", Polarity: "like", Source: "user_correction", EvidenceID: "correction"},
		{Kind: "genre", Value: "science fiction", Weight: 1, Scope: "show", Polarity: "like", Source: "confirmed_inference", EvidenceID: "show-pref"},
	}
	got := rankCandidates(rankingRequest{Candidates: candidates, Facts: facts, Taste: signals})
	if len(got) != 2 || got[0].Item.ID != "movie" {
		t.Fatalf("correction should override hard avoid and genre alias should match: %#v", got)
	}
	if len(got[0].Evidence) != 1 || got[0].Evidence[0] != (rankingEvidence{Kind: "taste_preference", Value: 1, ID: "correction"}) || got[0].ReasonKey != "taste.preference.like" {
		t.Fatalf("movie evidence = %#v, reason key %q", got[0].Evidence, got[0].ReasonKey)
	}
	if len(got[1].Evidence) != 1 || got[1].Evidence[0].ID != "show-pref" {
		t.Fatalf("show-specific evidence leaked or disappeared: %#v", got[1])
	}
}

func TestRankCandidatesTasteTypedScopeWinsGlobalConflictAndHardWinsSamePolarity(t *testing.T) {
	candidate := discoveryItem{ID: "movie", Type: "movie"}
	facts := map[string]verifiedCandidateFacts{"movie:movie": {Genres: []string{"Mystery"}}}
	got := rankCandidates(rankingRequest{
		Candidates: []discoveryItem{candidate}, Facts: facts,
		Taste: []tasteSignal{
			{Kind: "genre", Value: "mystery", Weight: 1, Scope: "all", Polarity: "avoid", Source: "user_explicit", EvidenceID: "global"},
			{Kind: "genre", Value: "mystery", Weight: 1, Scope: "movie", Polarity: "like", Source: "user_explicit", EvidenceID: "typed"},
		},
	})
	if len(got) != 1 || got[0].ReasonKey != "taste.preference.like" || len(got[0].Evidence) != 1 || got[0].Evidence[0].ID != "typed" {
		t.Fatalf("typed preference should resolve global conflict: %#v", got)
	}

	got = rankCandidates(rankingRequest{
		Candidates: []discoveryItem{candidate}, Facts: facts,
		Taste: []tasteSignal{
			{Kind: "genre", Value: "mystery", Scope: "all", Polarity: "avoid", Source: "user_explicit", EvidenceID: "soft"},
			{Kind: "genre", Value: "mystery", Scope: "movie", Polarity: "avoid", Hard: true, Source: "user_explicit", EvidenceID: "hard"},
		},
	})
	if len(got) != 0 {
		t.Fatalf("typed hard explicit avoid should survive same-priority alias tie: %#v", got)
	}
}

func TestRankCandidatesTasteAvoidIsBoundedSoftPenaltyWithOpaqueEvidence(t *testing.T) {
	candidates := []discoveryItem{{ID: "avoid", Type: "movie"}, {ID: "other", Type: "movie"}}
	facts := map[string]verifiedCandidateFacts{
		"movie:avoid": {Genres: []string{"Comedy"}},
		"movie:other": {Genres: []string{"Drama"}},
	}
	got := rankCandidates(rankingRequest{Candidates: candidates, Facts: facts, Taste: []tasteSignal{{Kind: "genre", Value: "comedy", Weight: 8, Polarity: "avoid", Source: "confirmed_inference", EvidenceID: "pref-opaque"}}})
	if len(got) != 2 || got[0].Item.ID != "other" || got[1].Score != -maxTasteScore*0.5 {
		t.Fatalf("soft avoid ranking or cap = %#v", got)
	}
	if len(got[1].Evidence) != 1 || got[1].Evidence[0] != (rankingEvidence{Kind: "taste_preference", Value: -1, ID: "pref-opaque"}) || got[1].ReasonKey != "taste.preference.avoid" {
		t.Fatalf("soft avoid evidence = %#v, reason key %q", got[1].Evidence, got[1].ReasonKey)
	}
	if got[1].Reason == "" || got[1].Reason == "Matches a genre preference you supplied." {
		t.Fatalf("soft avoid received a positive reason: %#v", got[1])
	}
}

func TestRankCandidatesTasteReasonOverridesLibraryCount(t *testing.T) {
	got := rankCandidates(rankingRequest{
		Candidates: []discoveryItem{{ID: "match", Type: "movie"}},
		TypeCounts: map[string]int{"movie": 10},
		Facts:      map[string]verifiedCandidateFacts{"movie:match": {Genres: []string{"Drama"}}},
		Taste:      []tasteSignal{{Kind: "genre", Value: "drama", Weight: 1, Source: "user_explicit", EvidenceID: "opaque"}},
	})
	if len(got) != 1 || got[0].ReasonKey != "taste.preference.like" || got[0].Reason != "Reflects a saved genre preference." {
		t.Fatalf("library reason shadowed taste: %#v", got)
	}
}

func TestRankCandidatesTasteEvidenceOrderAndNoSignalParity(t *testing.T) {
	candidate := discoveryItem{ID: "match", Type: "movie"}
	facts := map[string]verifiedCandidateFacts{"movie:match": {Genres: []string{"Drama", "Comedy"}}}
	base := rankCandidates(rankingRequest{Candidates: []discoveryItem{candidate}})
	withoutSignals := rankCandidates(rankingRequest{Candidates: []discoveryItem{candidate}, Taste: []tasteSignal{{Kind: "genre", Value: "unknown", Weight: 1}}})
	if base[0].Score != withoutSignals[0].Score || base[0].Reason != withoutSignals[0].Reason {
		t.Fatalf("unmatched taste changed candidate: %#v vs %#v", base, withoutSignals)
	}
	signals := []tasteSignal{
		{Kind: "genre", Value: "Drama", Weight: 1, Source: "user_explicit", EvidenceID: "b"},
		{Kind: "genre", Value: "Comedy", Weight: 1, Source: "user_explicit", EvidenceID: "a"},
	}
	got := rankCandidates(rankingRequest{Candidates: []discoveryItem{candidate}, Facts: facts, Taste: signals})
	if len(got[0].Evidence) != 2 || got[0].Evidence[0].ID != "a" || got[0].Evidence[1].ID != "b" {
		t.Fatalf("evidence order depends on signal input: %#v", got[0].Evidence)
	}
}
