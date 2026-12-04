package auth

import (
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
	}, map[string]int{"show": 2})
	if len(got) != 3 || got[0].Offer != offer || got[1].Type != "show" || got[2].Type != "movie" {
		t.Fatalf("ranked conversation candidates = %#v", got)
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

func TestRankCandidatesUsesTypedExclusionsAndEvidence(t *testing.T) {
	candidates := []discoveryItem{{ID: "42", Type: "movie"}, {ID: "42", Type: "show"}, {ID: "43", Type: "movie"}}
	got := rankCandidates(rankingRequest{
		Candidates: candidates,
		Excluded:   map[string]struct{}{"show:42": {}},
		TypeCounts: map[string]int{"movie": 2},
	})
	if len(got) != 2 || got[0].Item.ID != "42" || got[0].Score != 2 || len(got[0].Evidence) != 1 || got[0].Evidence[0].Kind != "library_type_count" {
		t.Fatalf("ranked candidates = %#v", got)
	}
	if got[1].Item.ID != "43" || got[1].Reason != got[0].Reason {
		t.Fatalf("stable same-type ranking = %#v", got)
	}
}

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
