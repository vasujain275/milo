package auth

import (
	"reflect"
	"testing"
	"time"
)

func TestBuildTonightAIShortlistIncludesOffTrendingWatchlist(t *testing.T) {
	discovery := discoveryResponse{Source: "fixture", UpdatedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Sections: []discoverySection{{Type: "movie", Items: []discoveryItem{{ID: "2", Type: "movie", Title: "Trending"}}}}}
	input := tonightAIInput{
		Request:   tonightRequest{UseLibraryEvidence: true, MediaTypes: []string{"movie"}},
		Discovery: discovery,
		Library:   []libraryItem{{ID: "1", Type: "movie", Title: "Saved Mystery", Status: "plantowatch", UserRating: intPointer(9)}},
		Taste:     []tasteSignal{{Kind: "genre", Value: "Mystery", Weight: 0.5, Polarity: "like", Source: "user_explicit"}},
	}
	first, options := buildTonightAIShortlist(input)
	second, repeated := buildTonightAIShortlist(input)
	if !reflect.DeepEqual(options, repeated) || !reflect.DeepEqual(first, second) {
		t.Fatal("shortlist changed for identical fixture input")
	}
	if len(options) != 2 {
		t.Fatalf("got %d options, want watchlist and discovery candidates", len(options))
	}
	var saved tonightAIOption
	savedFound := false
	for i := range options {
		if options[i].Item.ID == "1" && options[i].Source == "watchlist" {
			saved = options[i]
			savedFound = true
		}
	}
	if !savedFound {
		t.Fatalf("off-trending saved title missing from shortlist: %+v", options)
	}
	if saved.Item.Title != "Saved Mystery" || len(saved.Facts) == 0 || saved.Facts[0].Kind != "watchlist_status" || saved.Facts[0].Value != "plantowatch" {
		t.Fatalf("saved title evidence missing: %+v", saved)
	}
	if first.Status != "ready" || len(first.Items) != 0 {
		t.Fatalf("shortlist response must wait for grounded selection: %+v", first)
	}
}

func TestBuildTonightAIShortlistEnforcesConsentTogetherAndHardLimits(t *testing.T) {
	genre := []string{"Mystery"}
	input := tonightAIInput{
		Request:   tonightRequest{UseLibraryEvidence: false, UseTasteProfile: false, MediaTypes: []string{"movie"}},
		Discovery: discoveryResponse{Sections: []discoverySection{{Type: "movie", Items: []discoveryItem{{ID: "2", Type: "movie", Title: "Mystery", genres: &genre, runtimeMinutes: intPointer(80)}}}}},
		Library:   []libraryItem{{ID: "1", Type: "movie", Title: "Saved", Status: "plantowatch"}},
		Taste:     []tasteSignal{{Kind: "genre", Value: "Mystery", Weight: 1, Polarity: "like", Source: "user_explicit", EvidenceID: "private"}},
	}
	_, options := buildTonightAIShortlist(input)
	if len(options) != 1 || options[0].Source != "discovery" {
		t.Fatalf("library consent or taste consent was ignored: %+v", options)
	}
	for _, fact := range options[0].Facts {
		if fact.Kind == "genre_like" || fact.Value == "private" {
			t.Fatalf("unconsented private taste escaped: %+v", fact)
		}
	}
	input.Request.UseTasteProfile = true
	input.Request.UseLibraryEvidence = true
	input.Request.Constraints.Together = boolp(true)
	input.Request.Constraints.GroupPrompt = stringp("mystery")
	response, options := buildTonightAIShortlist(input)
	if response.Status != "ready" || len(options) != 1 || options[0].Source != "discovery" || options[0].Item.ID != "2" {
		t.Fatalf("Together must retain matching public discovery while suppressing watchlist: response=%+v options=%+v", response, options)
	}
	for _, option := range options {
		for _, fact := range option.Facts {
			if fact.Kind == "watchlist_status" {
				t.Fatalf("Together prompt candidate leaked watchlist source: %+v", option)
			}
		}
	}
	input.Request.Constraints.GroupPrompt = stringp("comedy")
	response, options = buildTonightAIShortlist(input)
	if response.Status != "no_fit" || len(options) != 0 {
		t.Fatalf("together hard genre constraint did not fail closed: response=%+v options=%+v", response, options)
	}
	input.Request.Constraints.GroupPrompt = nil
	input.Request.Constraints.Together = boolp(false)
	input.Request.Constraints.AvailableMinutes = intPointer(60)
	response, options = buildTonightAIShortlist(input)
	if response.Status != "no_fit" || len(options) != 0 {
		t.Fatalf("unknown watchlist runtime should be excluded: response=%+v options=%+v", response, options)
	}
	input.Request.Constraints.AvailableMinutes = nil
	input.Request.Constraints.ContentLimits = []string{"violence"}
	response, options = buildTonightAIShortlist(input)
	if response.Status != "no_fit" || len(options) != 0 {
		t.Fatalf("unknown content ratings should fail closed: response=%+v options=%+v", response, options)
	}
}

func TestBuildTonightAIShortlistExcludesStaleAndIneligibleLibrary(t *testing.T) {
	input := tonightAIInput{
		Request:      tonightRequest{UseLibraryEvidence: true},
		Discovery:    discoveryResponse{Sections: []discoverySection{{Type: "movie", Items: []discoveryItem{{ID: "4", Type: "movie", Title: "Fresh discovery"}}}}},
		LibraryStale: true,
		Library: []libraryItem{
			{ID: "1", Type: "movie", Title: "Stale plan", Status: "plantowatch"},
			{ID: "2", Type: "movie", Title: "Watched", Status: "completed"},
			{ID: "3", Type: "movie", Title: "Dropped", Status: "dropped"},
		},
	}
	_, options := buildTonightAIShortlist(input)
	if len(options) != 1 || options[0].Item.ID != "4" {
		t.Fatalf("stale or ineligible library title entered shortlist: %+v", options)
	}
}

func TestBalanceTonightAISourcesKeepsRankOrderAndBothSources(t *testing.T) {
	options := []tonightAIOption{
		{Item: tonightItem{ID: "1", Type: "movie"}, Source: "discovery"},
		{Item: tonightItem{ID: "2", Type: "movie"}, Source: "discovery"},
		{Item: tonightItem{ID: "3", Type: "movie"}, Source: "watchlist"},
		{Item: tonightItem{ID: "4", Type: "movie"}, Source: "discovery"},
	}
	got := balanceTonightAISources(options, 3)
	if len(got) != 3 || got[0].Item.ID != "1" || got[1].Item.ID != "2" || got[2].Item.ID != "3" {
		t.Fatalf("source balancing changed ranking unexpectedly: %+v", got)
	}
}
