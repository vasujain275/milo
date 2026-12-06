package auth

import (
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/vasujain275/milo/internal/conversation"
)

func TestRankRecommendationsColdStartBalancesTypesAndExcludesTypedIDs(t *testing.T) {
	discovery := recommendationFixture()
	updated := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	got := rankRecommendations(discovery, []libraryItem{{ID: "42", Type: "show", Status: "dropped"}}, &updated, true)
	if !got.ColdStart || !got.LibraryStale || got.LibraryUpdatedAt != &updated || len(got.Items) != recommendationLimit {
		t.Fatalf("cold-start response = %#v", got)
	}
	wantTypes := []string{"movie", "show", "anime", "movie", "show", "anime"}
	for i, want := range wantTypes {
		if got.Items[i].Type != want {
			t.Fatalf("cold-start type at %d = %q, want %q", i, got.Items[i].Type, want)
		}
	}
	if got.Items[0].ID != "42" || got.Items[1].ID == "42" || got.Items[1].Type != "show" || got.Items[2].ID != "42" {
		t.Fatalf("typed exclusion/collision handling = %#v", got.Items[:3])
	}
	if got.Items[0].Reason != "A trending pick to get you started." {
		t.Fatalf("cold-start reason = %q", got.Items[0].Reason)
	}
}

func TestRankConversationCandidatesUsesConsentSignalsAndKeepsActionFirst(t *testing.T) {
	offer := &conversation.ActionOffer{Action: "watchlist"}
	got := rankConversationCandidates([]conversation.Candidate{
		{ID: "1", Type: "movie", Title: "Movie"},
		{ID: "2", Type: "show", Title: "Show"},
		{ID: "3", Type: "anime", Title: "Action", Offer: offer},
	}, map[string]int{"show": 2}, nil, nil)
	if len(got) != 3 || got[0].Offer != offer || got[1].Type != "show" || got[1].Reason != "Based on 2 completed or currently watching show titles." || got[2].Type != "movie" || got[2].Reason != "A title from the available results." {
		t.Fatalf("ranked conversation candidates = %#v", got)
	}
}

func TestRankConversationCandidatesKeepsRequestedFeedbackTitleAndActionOffers(t *testing.T) {
	offer := &conversation.ActionOffer{Action: "watchlist"}
	got := rankConversationCandidates([]conversation.Candidate{
		{ID: "11", Type: "movie", Title: "Requested", Requested: true},
		{ID: "12", Type: "movie", Title: "Other"},
		{ID: "13", Type: "anime", Title: "Action", Offer: offer},
	}, nil, nil, nil, []directFeedbackSignal{{MediaType: "movie", ItemID: 11, Action: "not_for_me"}})
	if len(got) != 3 || got[0].Offer != offer || got[1].ID != "11" || !got[1].Requested {
		t.Fatalf("requested title/action offer after feedback = %#v", got)
	}
}

func TestRankRecommendationsUsesPositiveTypeCountsAndStableTies(t *testing.T) {
	discovery := recommendationFixture()
	discovery.Sections[1].Items = append(discovery.Sections[1].Items, discovery.Sections[1].Items[1])
	library := []libraryItem{
		{ID: "9001", Type: "show", Status: "watching"},
		{ID: "9002", Type: "show", Status: "completed"},
		{ID: "9003", Type: "anime", Status: "completed"},
		{ID: "42", Type: "movie", Status: "plantowatch"},
	}
	got := rankRecommendations(discovery, library, nil, false)
	if got.ColdStart || len(got.Items) != recommendationLimit {
		t.Fatalf("personalized response = %#v", got)
	}
	if got.Items[0].Type != "show" || got.Items[0].Reason != "Based on 2 completed or currently watching show titles." {
		t.Fatalf("highest positive signal = %#v", got.Items[0])
	}
	if got.Items[5].Type != "anime" || got.Items[5].Reason != "Based on 1 completed or currently watching anime title." {
		t.Fatalf("second signal = %#v", got.Items[5])
	}
	if got.Items[10].Type != "movie" || got.Items[10].ID != "43" || got.Items[10].Reason != "A trending SIMKL pick." {
		t.Fatalf("stable zero-score order or all-status exclusion = %#v", got.Items[10])
	}
	show43 := 0
	for _, item := range got.Items {
		if item.Type == "show" && item.ID == "43" {
			show43++
		}
	}
	if show43 != 1 {
		t.Fatalf("duplicate typed discovery ID appeared %d times", show43)
	}
}

func TestRankerUsesWiderCandidatePoolOnlyWhenEnabled(t *testing.T) {
	items := make([]discoveryItem, discoveryCandidateLimit)
	library := make([]libraryItem, discoveryCandidateLimit-1)
	for i := range items {
		id := strconv.Itoa(i + 1)
		items[i] = discoveryItem{ID: id, Type: "movie", Title: "Movie " + id}
		if i < len(library) {
			library[i] = libraryItem{ID: id, Type: "movie", Status: "completed"}
		}
	}
	discovery := discoveryResponse{Source: "SIMKL", Sections: []discoverySection{{Type: "movie", Items: items}}}
	optIn := rankRecommendations(discovery, library, nil, false)
	if len(optIn.Items) != 1 || optIn.Items[0].ID != strconv.Itoa(discoveryCandidateLimit) {
		t.Fatalf("opt-in ranker did not reach source-bound candidate %d: %#v", discoveryCandidateLimit, optIn.Items)
	}
	rollback := legacyRankRecommendations(discoveryPresentation(discovery), library, nil, false)
	if len(rollback.Items) != 0 {
		t.Fatalf("flag-off fallback searched beyond its previous 12 candidates: %#v", rollback.Items)
	}
}

func TestConversationFeedbackRanksFullDiscoveryPoolBeforeCandidateCap(t *testing.T) {
	comedy, mystery := []string{"Comedy"}, []string{"Mystery"}
	items := make([]discoveryItem, 14)
	for i := 0; i < 12; i++ {
		items[i] = discoveryItem{ID: strconv.Itoa(i + 1), Type: "movie", Title: "Comedy", genres: &comedy}
	}
	items[12] = discoveryItem{ID: "13", Type: "movie", Title: "Loved seed", genres: &mystery}
	items[13] = discoveryItem{ID: "14", Type: "movie", Title: "Related", genres: &mystery}
	discovery := discoveryResponse{Sections: []discoverySection{{Type: "movie", Items: items}}}

	withoutFeedback := rankRecommendationItems(discovery, nil, nil, nil, nil)
	if len(withoutFeedback) < maxConversationCandidates || withoutFeedback[0].ID != "1" {
		t.Fatalf("baseline discovery ranking = %#v", withoutFeedback)
	}
	feedback := []directFeedbackSignal{{MediaType: "movie", ItemID: 13, Action: "loved"}}
	withFeedback := rankRecommendationItems(discovery, nil, nil, nil, feedback)
	if len(withFeedback) < maxConversationCandidates || withFeedback[0].ID != "14" || withFeedback[0].ReasonKey != "recommendation.feedback.loved_related" {
		t.Fatalf("feedback did not rank related title before the conversation cap: %#v", withFeedback[:maxConversationCandidates])
	}
	if len(withFeedback[:maxConversationCandidates]) != maxConversationCandidates {
		t.Fatalf("conversation candidate cap changed: %d", len(withFeedback[:maxConversationCandidates]))
	}
}

func TestDiscoveryFactsKeepTypedIdentityAndVerifiedMetadata(t *testing.T) {
	minutes := 25
	genres := []string{"Drama"}
	candidates := []discoveryItem{
		{ID: "42", Type: "movie", genres: &genres, runtimeMinutes: &minutes},
		{ID: "42", Type: "show"},
	}
	facts := discoveryFacts(candidates)
	maxRuntime := 30
	got := rankCandidates(rankingRequest{
		Candidates:  candidates,
		Facts:       facts,
		Constraints: rankingConstraints{MediaType: "movie", MaxRuntime: &maxRuntime, RequiredGenre: "drama"},
	})
	if len(got) != 1 || got[0].Item.Type != "movie" || got[0].Item.ID != "42" {
		t.Fatalf("typed SIMKL facts were not applied to matching identity: %#v", got)
	}
	if _, exists := facts["show:42"]; exists {
		t.Fatalf("metadata leaked across typed identity: %#v", facts)
	}
	unknown := discoveryFacts([]discoveryItem{{ID: "unknown", Type: "movie"}})
	if got := rankCandidates(rankingRequest{Candidates: []discoveryItem{{ID: "unknown", Type: "movie"}}, Facts: unknown, Constraints: rankingConstraints{RequiredGenre: "drama"}}); len(got) != 0 {
		t.Fatalf("missing metadata passed hard constraint: %#v", got)
	}
}

func TestLegacyRankRecommendationsPreservesRollbackOrdering(t *testing.T) {
	discovery := recommendationFixture()
	got := legacyRankRecommendations(discovery, []libraryItem{{ID: "42", Type: "show", Status: "dropped"}}, nil, false)
	if !got.ColdStart || len(got.Items) != recommendationLimit {
		t.Fatalf("legacy cold-start response = %#v", got)
	}
	for i, want := range []string{"movie", "show", "anime", "movie", "show", "anime"} {
		if got.Items[i].Type != want {
			t.Fatalf("legacy cold-start type[%d] = %q, want %q", i, got.Items[i].Type, want)
		}
	}
	got = legacyRankRecommendations(discovery, []libraryItem{{ID: "1", Type: "show", Status: "watching"}}, nil, false)
	if got.Items[0].Type != "show" || got.Items[0].Reason != "Based on 1 completed or currently watching show title." {
		t.Fatalf("legacy library ordering/reason = %#v", got.Items[0])
	}
}

func TestRankCandidatesUsesTypedExclusionsAndEvidence(t *testing.T) {
	candidates := []discoveryItem{{ID: "42", Type: "movie"}, {ID: "42", Type: "show"}, {ID: "43", Type: "movie"}}
	got := rankCandidates(rankingRequest{
		Candidates: candidates,
		Excluded:   map[string]struct{}{"show:42": {}},
		TypeCounts: map[string]int{"movie": 2},
	})
	if len(got) != 2 || got[0].Item.ID != "42" || got[0].Score != 0.05 || len(got[0].Evidence) != 1 || got[0].Evidence[0].Kind != "library_type_count" {
		t.Fatalf("ranked candidates = %#v", got)
	}
	if got[0].Reason != "Based on 2 completed or currently watching movie titles." || got[1].Item.ID != "43" || got[1].Reason != got[0].Reason {
		t.Fatalf("stable same-type ranking = %#v", got)
	}
}

func TestRankCandidatesRequiresVerifiedHardConstraintFacts(t *testing.T) {
	maxRuntime, releaseFrom := 100, 2000
	candidates := []discoveryItem{{ID: "unknown", Type: "movie"}, {ID: "known", Type: "movie"}}
	facts := map[string]verifiedCandidateFacts{
		"movie:known": {RuntimeMinutes: ptrInt(90), Genres: []string{"Drama"}, ReleaseYear: ptrInt(2005)},
	}
	got := rankCandidates(rankingRequest{
		Candidates:  candidates,
		Facts:       facts,
		Constraints: rankingConstraints{MediaType: "movie", MaxRuntime: &maxRuntime, RequiredGenre: "drama", ReleaseFrom: &releaseFrom},
	})
	if len(got) != 1 || got[0].Item.ID != "known" {
		t.Fatalf("unknown facts passed hard constraints: %#v", got)
	}
	if got := rankCandidates(rankingRequest{Candidates: candidates, Constraints: rankingConstraints{MediaType: "show"}}); len(got) != 0 {
		t.Fatalf("wrong media type passed hard constraint: %#v", got)
	}
}

func TestRankCandidatesRejectsKnownHardViolations(t *testing.T) {
	candidate := discoveryItem{ID: "known", Type: "movie"}
	known := verifiedCandidateFacts{RuntimeMinutes: ptrInt(150), Genres: []string{"Comedy"}, ReleaseYear: ptrInt(1990)}
	for name, constraints := range map[string]rankingConstraints{
		"runtime": {MaxRuntime: ptrInt(100)},
		"genre":   {RequiredGenre: "drama"},
		"release": {ReleaseFrom: ptrInt(2000)},
	} {
		t.Run(name, func(t *testing.T) {
			if got := rankCandidates(rankingRequest{Candidates: []discoveryItem{candidate}, Facts: map[string]verifiedCandidateFacts{"movie:known": known}, Constraints: constraints}); len(got) != 0 {
				t.Fatalf("known %s violation ranked: %#v", name, got)
			}
		})
	}
}

func TestRankCandidatesUnknownRuntimeGenreAndReleaseFailClosed(t *testing.T) {
	candidate := discoveryItem{ID: "1", Type: "movie"}
	for name, constraints := range map[string]rankingConstraints{
		"runtime": {MaxRuntime: ptrInt(100)},
		"genre":   {RequiredGenre: "drama"},
		"release": {ReleaseFrom: ptrInt(2000)},
	} {
		t.Run(name, func(t *testing.T) {
			if got := rankCandidates(rankingRequest{Candidates: []discoveryItem{candidate}, Constraints: constraints}); len(got) != 0 {
				t.Fatalf("unknown %s ranked: %#v", name, got)
			}
		})
	}
}

func TestRankCandidatesSoftTasteReordersWithoutFilteringAndIsOptIn(t *testing.T) {
	candidates := []discoveryItem{{ID: "first", Type: "movie"}, {ID: "second", Type: "movie"}}
	facts := map[string]verifiedCandidateFacts{
		"movie:first":  {Genres: []string{"Comedy"}},
		"movie:second": {Genres: []string{"Drama"}},
	}
	constraints := rankingConstraints{MediaType: "movie"}
	withoutTaste := rankCandidates(rankingRequest{Candidates: candidates, Facts: facts, Constraints: constraints})
	withTaste := rankCandidates(rankingRequest{Candidates: candidates, Facts: facts, Constraints: constraints, Taste: []tasteSignal{{Kind: "genre", Value: "drama", Weight: 1}}})
	if len(withoutTaste) != 2 || withoutTaste[0].Item.ID != "first" || len(withTaste) != 2 || withTaste[0].Item.ID != "second" {
		t.Fatalf("opt-in taste ranking = %#v / %#v", withoutTaste, withTaste)
	}
	if len(withTaste[0].Evidence) != 1 || withTaste[0].Evidence[0].Kind != "genre_preference_match" || withTaste[0].Reason != "Matches a genre preference you supplied." {
		t.Fatalf("taste reason lacks matching evidence: %#v", withTaste[0])
	}
	if withTaste[0].Score > maxTasteScore || withTaste[1].Score > maxTasteScore {
		t.Fatalf("taste score exceeded documented bound: %#v", withTaste)
	}
}

func TestRankCandidatesDirectFeedbackIsTypedBoundedAndBelowExplicitTaste(t *testing.T) {
	candidates := []discoveryItem{
		{ID: "11", Type: "movie"},
		{ID: "12", Type: "show"},
		{ID: "13", Type: "movie"},
		{ID: "14", Type: "movie"},
	}
	facts := map[string]verifiedCandidateFacts{
		"movie:11": {Genres: []string{"Mystery"}},
		"show:12":  {Genres: []string{"Mystery"}},
		"movie:13": {Genres: []string{"Mystery"}},
		"movie:14": {Genres: []string{"Comedy"}},
	}
	feedback := []directFeedbackSignal{{MediaType: "movie", ItemID: 11, Action: "loved"}}
	got := rankCandidates(rankingRequest{Candidates: candidates, Facts: facts, Feedback: feedback})
	if len(got) != 4 || got[0].Item.ID != "12" || got[0].ReasonKey != "recommendation.feedback.loved_related" || got[0].Reason != "Related to a title you marked as loved." {
		t.Fatalf("related feedback ranking = %#v", got)
	}
	for _, candidate := range got {
		if candidate.Item.ID == "11" && candidate.ReasonKey != "" {
			t.Fatalf("the loved title supported itself: %#v", candidate)
		}
	}
	got = rankCandidates(rankingRequest{Candidates: candidates, Facts: facts, Feedback: append(feedback, directFeedbackSignal{MediaType: "movie", ItemID: 13, Action: "loved"})})
	if got[0].Item.ID != "12" || got[0].Score-got[1].Score > maxFeedbackScore {
		t.Fatalf("repeated related feedback exceeded its cap: %#v", got[:2])
	}
	got = rankCandidates(rankingRequest{Candidates: candidates, Facts: facts, Feedback: []directFeedbackSignal{{MediaType: "movie", ItemID: 11, Action: "not_for_me"}}})
	if len(got) != 3 || got[0].Item.Type+":"+got[0].Item.ID == "movie:11" {
		t.Fatalf("typed negative feedback did not suppress exact title: %#v", got)
	}
	got = rankCandidates(rankingRequest{Candidates: candidates, Facts: facts, Feedback: []directFeedbackSignal{{MediaType: "show", ItemID: 11, Action: "not_for_me"}}})
	if len(got) != 4 {
		t.Fatalf("negative feedback crossed media type: %#v", got)
	}
	got = rankCandidates(rankingRequest{
		Candidates: candidates, Facts: facts, Feedback: feedback,
		Taste: []tasteSignal{{Kind: "genre", Value: "comedy", Scope: "movie", Weight: 1, Polarity: "like", Source: "user_explicit"}},
	})
	if got[0].Item.ID != "14" || got[0].ReasonKey != "taste.preference.like" {
		t.Fatalf("direct feedback overtook explicit saved taste: %#v", got)
	}
	got = rankCandidates(rankingRequest{
		Candidates: candidates, Facts: facts, Feedback: feedback,
		Taste: []tasteSignal{{Kind: "genre", Value: "mystery", Scope: "all", Weight: 1, Polarity: "avoid", Source: "user_explicit"}},
	})
	if got[0].Item.ID != "14" {
		t.Fatalf("Loved feedback overrode explicit saved avoid: %#v", got)
	}
	for _, candidate := range got {
		if candidate.Item.ID == "12" && (candidate.ReasonKey != "taste.preference.avoid" || candidate.Score >= 0) {
			t.Fatalf("Loved boost overrode explicit saved avoid: %#v", candidate)
		}
	}
}

func TestRankCandidatesRejectsNonFiniteTasteWeightsAndBoundsScores(t *testing.T) {
	candidates := []discoveryItem{{ID: "match", Type: "movie"}, {ID: "no-match", Type: "movie"}}
	facts := map[string]verifiedCandidateFacts{
		"movie:match":    {Genres: []string{"Drama"}},
		"movie:no-match": {Genres: []string{"Comedy"}},
	}
	for _, weight := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		got := rankCandidates(rankingRequest{
			Candidates: candidates,
			Facts:      facts,
			TypeCounts: map[string]int{"movie": 10},
			Taste:      []tasteSignal{{Kind: "genre", Value: "drama", Weight: weight}},
		})
		if len(got) != 2 || got[0].Item.ID != "match" {
			t.Fatalf("non-finite weight changed stable order: weight=%v ranking=%#v", weight, got)
		}
		for _, candidate := range got {
			if math.IsNaN(candidate.Score) || math.IsInf(candidate.Score, 0) || candidate.Score != maxLibraryScore {
				t.Fatalf("non-finite or excessive score for weight %v: %#v", weight, candidate)
			}
		}
	}

	got := rankCandidates(rankingRequest{
		Candidates: candidates,
		Facts:      facts,
		TypeCounts: map[string]int{"movie": 10},
		Taste:      []tasteSignal{{Kind: "genre", Value: "drama", Weight: 10}},
	})
	if len(got) != 2 || got[0].Item.ID != "match" {
		t.Fatalf("valid finite taste weight did not rank match first: %#v", got)
	}
	for _, candidate := range got {
		if math.IsNaN(candidate.Score) || math.IsInf(candidate.Score, 0) || candidate.Score < 0 || candidate.Score > maxLibraryScore+maxTasteScore {
			t.Fatalf("valid score outside documented bounds: %#v", candidate)
		}
	}
}

func TestRankCandidatesEmptyInput(t *testing.T) {
	if got := rankCandidates(rankingRequest{}); len(got) != 0 {
		t.Fatalf("empty ranking = %#v", got)
	}
}

func ptrInt(value int) *int { return &value }

func recommendationFixture() discoveryResponse {
	sections := make([]discoverySection, 0, 3)
	for _, media := range []string{"movie", "show", "anime"} {
		items := make([]discoveryItem, 0, 5)
		for _, id := range []string{"42", "43", "44", "45", "46"} {
			items = append(items, discoveryItem{ID: id, Type: media, Title: media + " " + id, URL: "https://simkl.com"})
		}
		sections = append(sections, discoverySection{Type: media, Items: items})
	}
	return discoveryResponse{Source: "SIMKL", UpdatedAt: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), Sections: sections}
}
