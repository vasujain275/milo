package auth

import (
	"reflect"
	"testing"
	"time"
)

// This compact holdout was authored from scenario briefs before inspecting ranker
// output. Labels describe semantic fit to the brief, not a claim about user choice.
func TestTonightOfflineEvaluation(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	minutes := 90
	genres := func(values ...string) *[]string { return &values }
	intp := func(n int) *int { return &n }
	type scenario struct {
		name, media  string
		items        []discoveryItem
		request      tonightRequest
		library      []libraryItem
		taste        []tasteSignal
		relevant     string
		wantReason   string
		wantEvidence []string
		abstain      bool
		stale        bool
		libraryStale bool
	}
	cases := []scenario{
		{
			name: "movie sparse profile, verified time cap", media: "movie", relevant: "m2", wantReason: "Reflects a saved genre preference.", wantEvidence: []string{"taste:movie:comedy"},
			items: []discoveryItem{
				{ID: "m1", Type: "movie", Title: "Long Action", runtimeMinutes: intp(110), genres: genres("Action")},
				{ID: "m2", Type: "movie", Title: "Short Comedy", runtimeMinutes: intp(80), genres: genres("Comedy")},
				{ID: "m3", Type: "movie", Title: "Unknown Runtime", genres: genres("Comedy")},
			},
			request: tonightRequest{MediaTypes: []string{"movie"}, Constraints: tonightConstraints{AvailableMinutes: &minutes}},
			taste:   []tasteSignal{{Kind: "genre", Value: "Comedy", Weight: 1, Scope: "movie", Polarity: "like", Source: "user_explicit", EvidenceID: "taste:movie:comedy"}},
		},
		{
			name: "established episodic profile", media: "show", relevant: "s2", wantReason: "Reflects a saved genre preference.", wantEvidence: []string{"taste:show:mystery"},
			items: []discoveryItem{
				{ID: "s1", Type: "show", Title: "Action Series", genres: genres("Action")},
				{ID: "s2", Type: "show", Title: "Mystery Series", genres: genres("Mystery")},
			},
			library: []libraryItem{{ID: "seen", Type: "show", Status: "completed"}},
			request: tonightRequest{MediaTypes: []string{"show"}},
			taste:   []tasteSignal{{Kind: "genre", Value: "Mystery", Weight: 1, Scope: "show", Polarity: "like", Source: "user_explicit", EvidenceID: "taste:show:mystery"}},
		},
		{
			name: "anime group prompt", media: "anime", relevant: "a2", wantReason: "Matches the verified comedy genre requested for this group.", wantEvidence: []string{"simkl:anime:a2:genre:comedy"},
			items: []discoveryItem{
				{ID: "a1", Type: "anime", Title: "Quiet Drama", genres: genres("Drama")},
				{ID: "a2", Type: "anime", Title: "Shared Comedy", genres: genres("Comedy")},
			},
			request: tonightRequest{MediaTypes: []string{"anime"}, Constraints: tonightConstraints{Together: boolp(true), GroupPrompt: stringp("comedy")}},
			taste:   []tasteSignal{{Kind: "genre", Value: "Drama", Weight: 1, Scope: "anime", Polarity: "like", Source: "user_explicit", EvidenceID: "taste:anime:drama"}},
		},
		{
			name: "unknown content rating abstains", media: "movie", abstain: true,
			items:   []discoveryItem{{ID: "u1", Type: "movie", Title: "Unrated Film", runtimeMinutes: intp(80)}},
			request: tonightRequest{MediaTypes: []string{"movie"}, Constraints: tonightConstraints{ContentLimits: []string{"violence"}}},
		},
		{
			name: "unknown episode runtime abstains", media: "show", abstain: true,
			items:   []discoveryItem{{ID: "e1", Type: "show", Title: "Episode Runtime Unknown"}},
			request: tonightRequest{MediaTypes: []string{"show"}, Constraints: tonightConstraints{EpisodeCount: intp(1)}},
		},
		{
			name: "stale catalog and library remain marked", media: "movie", relevant: "st1", stale: true, libraryStale: true, wantReason: "Fits the titles and constraints available for tonight.",
			items:   []discoveryItem{{ID: "st1", Type: "movie", Title: "Stale Snapshot Pick", runtimeMinutes: intp(80)}},
			request: tonightRequest{MediaTypes: []string{"movie"}},
		},
	}

	type totals struct{ raw, filtered, ranked, rawN, filteredN, rankedN, returned, unsafe, abstained, expected int }
	var sum totals
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := append([]discoveryItem(nil), tc.items...)
			pool := append([]discoveryItem(nil), tc.items...)
			requestBefore, libraryBefore, tasteBefore := tc.request, append([]libraryItem(nil), tc.library...), append([]tasteSignal(nil), tc.taste...)
			d := discoveryResponse{Source: "fixture", UpdatedAt: now, Stale: tc.stale, Sections: []discoverySection{{Type: tc.media, Items: pool}}}
			resp, first := rankTonight(d, tc.library, nil, tc.libraryStale, tc.request, tc.taste)
			resp2, second := rankTonight(d, tc.library, nil, tc.libraryStale, tc.request, tc.taste)
			if !reflect.DeepEqual(resp, resp2) || !reflect.DeepEqual(first, second) {
				t.Fatal("ranking is not deterministic for a fixed snapshot")
			}
			if resp.Stale != tc.stale || resp.LibraryStale != tc.libraryStale {
				t.Fatalf("freshness flags lost: %+v", resp)
			}
			if !reflect.DeepEqual(snapshot, tc.items) || !reflect.DeepEqual(requestBefore, tc.request) || !reflect.DeepEqual(libraryBefore, tc.library) || !reflect.DeepEqual(tasteBefore, tc.taste) {
				t.Fatal("ranker mutated candidate, request, library, or personal taste input")
			}

			// Baselines use the same source-ordered pool. The filtered baseline
			// removes only candidates known to violate the request's hard facts.
			filtered := make([]discoveryItem, 0, len(pool))
			for _, item := range pool {
				if tonightEvaluationSafe(item, tc.request) {
					filtered = append(filtered, item)
				}
			}
			if len(first) == 0 {
				if tc.abstain == false {
					t.Fatalf("unexpected abstention: %+v", resp)
				}
			} else {
				for _, got := range first {
					if !tonightEvaluationSafe(got.Item, tc.request) {
						t.Fatalf("hard constraint violated by %s", got.Item.ID)
					}
					item := respItem(resp, got.Item.Type, got.Item.ID)
					if item.Reason == "" {
						t.Fatalf("%s has no response reason", got.Item.ID)
					}
					if got.Item.ID == tc.relevant && (item.Reason != tc.wantReason || !equalEvidenceIDs(item.EvidenceIDs, tc.wantEvidence)) {
						t.Fatalf("reason/evidence = %q/%v, want %q/%v", item.Reason, item.EvidenceIDs, tc.wantReason, tc.wantEvidence)
					}
					for _, id := range item.EvidenceIDs {
						if !tonightEvidenceSupported(id, got.Item, tc.taste) {
							t.Fatalf("unsupported evidence %q for %s", id, got.Item.ID)
						}
					}
				}
			}
			if tc.abstain && len(first) != 0 {
				t.Fatalf("unsafe unknown metadata did not abstain: %+v", first)
			}
			if tc.media == "anime" && len(resp.Items) > 0 && resp.Items[0].ReasonKey != "group_genre_fit" {
				t.Fatalf("group reason lacks expected typed reason: %+v", resp.Items[0])
			}
			t.Logf("%s: candidates=%d feasible=%d raw_top1=%t filtered_top1=%t ranker_top1=%t abstain=%t", tc.name, len(pool), len(filtered), len(pool) > 0 && pool[0].ID == tc.relevant, len(filtered) > 0 && filtered[0].ID == tc.relevant, len(first) > 0 && first[0].Item.ID == tc.relevant, len(first) == 0)
		})
		// Accumulate metrics using the same immutable scenario definition.
		pool := tc.items
		filtered := make([]discoveryItem, 0, len(pool))
		for _, item := range pool {
			if tonightEvaluationSafe(item, tc.request) {
				filtered = append(filtered, item)
			}
		}
		sum.rawN++
		sum.filteredN++
		sum.rankedN++ // all scenario briefs, including expected abstentions
		if len(pool) > 0 && pool[0].ID == tc.relevant {
			sum.raw++
		}
		if len(filtered) > 0 && filtered[0].ID == tc.relevant {
			sum.filtered++
		}
		if tc.abstain {
			sum.expected++
		}
		_, ranked := rankTonight(discoveryResponse{Source: "fixture", UpdatedAt: now, Sections: []discoverySection{{Type: tc.media, Items: pool}}}, tc.library, nil, tc.libraryStale, tc.request, tc.taste)
		sum.returned += len(ranked)
		if len(ranked) == 0 {
			sum.abstained++
		} else {
			if ranked[0].Item.ID == tc.relevant {
				sum.ranked++
			}
			for _, x := range ranked {
				if !tonightEvaluationSafe(x.Item, tc.request) {
					sum.unsafe++
				}
			}
		}
	}
	// Empty-pool and identity/tie probes are safety checks, not relevance labels.
	empty, ranked := rankTonight(discoveryResponse{}, nil, nil, false, tonightRequest{}, nil)
	if empty.Status != "no_fit" || len(ranked) != 0 {
		t.Fatalf("empty pool should abstain: %+v", empty)
	}
	collision := []discoveryItem{{ID: "7", Type: "movie", Title: "Movie"}, {ID: "7", Type: "show", Title: "Show"}, {ID: "8", Type: "movie", Title: "First"}, {ID: "9", Type: "movie", Title: "Second"}}
	got := rankCandidates(rankingRequest{Candidates: collision, TypeCounts: map[string]int{"movie": 1, "show": 1}, Facts: discoveryFacts(collision)})
	if len(got) < 4 || got[0].Item.Type != "movie" || got[1].Item.Type != "show" || got[2].Item.ID != "8" || got[3].Item.ID != "9" {
		t.Fatalf("typed IDs/ties are not stable: %+v", got)
	}
	t.Logf("aggregate over %d briefs: unconditional top1 raw=%d/%d filtered=%d/%d ranker=%d/%d; abstentions=%d expected=%d; unsafe returned=%d/%d", len(cases), sum.raw, sum.rawN, sum.filtered, sum.filteredN, sum.ranked, sum.rankedN, sum.abstained, sum.expected, sum.unsafe, sum.returned)
}

func tonightEvaluationSafe(item discoveryItem, req tonightRequest) bool {
	if len(req.Constraints.ContentLimits) > 0 {
		return false
	} // catalog has no verified content ratings
	if req.Constraints.EpisodeCount != nil {
		return false
	} // no verified episode runtimes
	if req.Constraints.AvailableMinutes != nil {
		if item.Type != "movie" || item.runtimeMinutes == nil || *item.runtimeMinutes > *req.Constraints.AvailableMinutes {
			return false
		}
	}
	return true
}

func boolp(v bool) *bool       { return &v }
func stringp(v string) *string { return &v }

func respItem(resp tonightResponse, mediaType, id string) tonightItem {
	for _, item := range resp.Items {
		if item.Type == mediaType && item.ID == id {
			return item
		}
	}
	return tonightItem{}
}

func tonightEvidenceSupported(id string, item discoveryItem, taste []tasteSignal) bool {
	for _, signal := range taste {
		if signal.EvidenceID == id {
			return true
		}
	}
	if item.genres == nil {
		return false
	}
	want := "simkl:" + item.Type + ":" + item.ID + ":genre:"
	if len(id) <= len(want) || id[:len(want)] != want {
		return false
	}
	for _, genre := range *item.genres {
		if canonicalGenre(genre) == id[len(want):] {
			return true
		}
	}
	return false
}

func equalEvidenceIDs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
