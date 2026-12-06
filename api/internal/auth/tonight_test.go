package auth

import (
	"crypto/hmac"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const validTonightRequest = `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd"}`

func TestDecodeTonightRequestValidatesBoundsAndNulls(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{name: "valid", body: validTonightRequest, want: true},
		{name: "explicit null", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","constraints":{"mood":null}}`},
		{name: "unknown field", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","other":true}`},
		{name: "empty media types", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","media_types":[]}`},
		{name: "duplicate media type", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","media_types":["movie","movie"]}`},
		{name: "unsupported content limit", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","constraints":{"content_limits":["rating"]}}`},
		{name: "viewer count without together", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","constraints":{"viewer_count":2}}`},
		{name: "invalid episode count type", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","media_types":["movie"],"constraints":{"episode_count":1}}`},
		{name: "clear on initial request", body: `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","clear_constraints":["available_minutes"]}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", strings.NewReader(test.body))
			_, err := decodeTonightRequest(httptest.NewRecorder(), r)
			if (err == nil) != test.want {
				t.Fatalf("decodeTonightRequest() error = %v, want success %v", err, test.want)
			}
		})
	}
}

func TestTonightRefinementKindAcceptsOnlyExactSupportedPhrases(t *testing.T) {
	ref := &tonightRefinement{ImpressionID: "a206b092-c109-4f60-9cb4-bd8e33178a90", CandidateImpressionID: "30c6b09c-8c8e-49aa-9fd9-af2458b749cf"}
	for _, test := range []struct {
		text string
		kind string
	}{
		{"  SHORTER  ", "shorter"},
		{"Less   scary", "less_scary"},
		{"More like this", "more_like_this"},
	} {
		got, err := tonightRefinementKind(tonightRequest{RefineFrom: ref, Constraints: tonightConstraints{Mood: &test.text}})
		if err != nil || got != test.kind {
			t.Fatalf("tonightRefinementKind(%q) = %q, %v; want %q", test.text, got, err, test.kind)
		}
	}
	unsupported := "less scary, please"
	if _, err := tonightRefinementKind(tonightRequest{RefineFrom: ref, Constraints: tonightConstraints{Mood: &unsupported}}); err == nil {
		t.Fatal("unsupported refinement text was accepted")
	}
	mismatch := "less scary"
	if _, err := tonightRefinementKind(tonightRequest{RefineFrom: ref, RefinementKind: "shorter", Constraints: tonightConstraints{Mood: &mismatch}}); err == nil {
		t.Fatal("mismatched explicit kind and text were accepted")
	}
}

func TestInheritTonightControlsRequiresExplicitClears(t *testing.T) {
	prior := tonightControls{
		MediaTypes: []string{"show", "anime"}, AvailableMinutes: intPointer(180), EpisodeCount: intPointer(1),
		ContentLimits: []string{"violence"}, Together: true, ViewerCount: intPointer(3),
	}
	ref := &tonightRefinement{ImpressionID: "a206b092-c109-4f60-9cb4-bd8e33178a90", CandidateImpressionID: "30c6b09c-8c8e-49aa-9fd9-af2458b749cf"}
	req := tonightRequest{RefineFrom: ref, Constraints: tonightConstraints{ContentLimits: []string{}}}
	if err := inheritTonightControls(&req, prior); err != nil {
		t.Fatal(err)
	}
	if !equalTonightStrings(req.MediaTypes, prior.MediaTypes) || req.Constraints.AvailableMinutes == nil || *req.Constraints.AvailableMinutes != 180 || req.Constraints.EpisodeCount == nil || *req.Constraints.EpisodeCount != 1 || !equalTonightStrings(req.Constraints.ContentLimits, prior.ContentLimits) || req.Constraints.Together == nil || !*req.Constraints.Together || req.Constraints.ViewerCount == nil || *req.Constraints.ViewerCount != 3 {
		t.Fatalf("omitted/empty controls did not inherit: %#v", req)
	}

	req = tonightRequest{RefineFrom: ref, ClearConstraints: []string{"media_types", "together", "content_limits"}}
	if err := inheritTonightControls(&req, prior); err != nil {
		t.Fatal(err)
	}
	if !equalTonightStrings(req.MediaTypes, tonightMediaTypes) || req.Constraints.Together == nil || *req.Constraints.Together || req.Constraints.ViewerCount != nil || len(req.Constraints.ContentLimits) != 0 || req.Constraints.AvailableMinutes == nil || *req.Constraints.AvailableMinutes != 180 {
		t.Fatalf("explicit clears did not relax only named controls: %#v", req)
	}
}

func equalTonightStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRankTonightEnforcesVerifiedRuntimeAndUnsupportedHardFacts(t *testing.T) {
	minutes := 90
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	tooLong, short := 120, 80
	genres := []string{"Fantasy"}
	discovery := discoveryResponse{
		Source: "SIMKL", UpdatedAt: now,
		Sections: []discoverySection{{Type: "movie", Items: []discoveryItem{
			{ID: "100", Type: "movie", Title: "Long", URL: "https://simkl.com/movies/100/long", runtimeMinutes: &tooLong},
			{ID: "101", Type: "movie", Title: "Short", URL: "https://simkl.com/movies/101/short", runtimeMinutes: &short, genres: &genres},
		}}, {Type: "show", Items: []discoveryItem{{ID: "200", Type: "show", Title: "Series", URL: "https://simkl.com/tv/200/series"}}}},
	}
	req := tonightRequest{RequestID: "2d0a673e-e0bc-4a98-9b1e-1742346f16fd", Constraints: tonightConstraints{AvailableMinutes: &minutes}}
	got, ranked := rankTonight(discovery, nil, nil, true, req, nil)
	if got.Status != "ready" || len(ranked) != 1 || ranked[0].Item.ID != "101" {
		t.Fatalf("runtime-filtered result = status %q, ranked %#v", got.Status, ranked)
	}
	if got.Items[0].ConstraintMatch["available_minutes"] != "matched" {
		t.Fatalf("verified runtime match missing: %#v", got.Items[0].ConstraintMatch)
	}
	req.Constraints.ContentLimits = []string{"violence"}
	got, ranked = rankTonight(discovery, nil, nil, true, req, nil)
	if got.Status != "no_fit" || len(got.Items) != 0 || len(ranked) != 0 || !containsString(got.NoFitAxes, "content_limits") {
		t.Fatalf("unknown content ratings should fail closed: %#v, ranked %#v", got, ranked)
	}
	req.Constraints.ContentLimits = nil
	req.Constraints.EpisodeCount = intPointer(1)
	got, ranked = rankTonight(discovery, nil, nil, true, req, nil)
	if got.Status != "no_fit" || len(ranked) != 0 || !containsString(got.NoFitAxes, "episode_count") {
		t.Fatalf("episode count without verified episode runtime should not fit: %#v, ranked %#v", got, ranked)
	}
}

func TestRankTonightRefinementsUseOnlyVerifiedFacts(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	priorRuntime, shorterRuntime, equalRuntime, longRuntime := 112, 90, 112, 130
	priorGenres := []string{"Mystery", "Drama"}
	drama := []string{"Drama"}
	comedy := []string{"Comedy"}
	horror := []string{"Horror"}
	discovery := discoveryResponse{Source: "SIMKL", UpdatedAt: now, Sections: []discoverySection{{Type: "movie", Items: []discoveryItem{
		{ID: "700", Type: "movie", Title: "Prior", URL: "https://simkl.com/movies/700/prior", runtimeMinutes: &priorRuntime, genres: &priorGenres},
		{ID: "701", Type: "movie", Title: "Short drama", URL: "https://simkl.com/movies/701/short-drama", runtimeMinutes: &shorterRuntime, genres: &drama},
		{ID: "702", Type: "movie", Title: "Equal runtime", URL: "https://simkl.com/movies/702/equal", runtimeMinutes: &equalRuntime, genres: &drama},
		{ID: "703", Type: "movie", Title: "Long comedy", URL: "https://simkl.com/movies/703/comedy", runtimeMinutes: &longRuntime, genres: &comedy},
		{ID: "704", Type: "movie", Title: "Horror comedy", URL: "https://simkl.com/movies/704/horror", runtimeMinutes: &shorterRuntime, genres: &horror},
		{ID: "705", Type: "movie", Title: "Unknown genres", URL: "https://simkl.com/movies/705/unknown", runtimeMinutes: &shorterRuntime},
	}}}}
	source := &tonightRefinementSource{MediaType: "movie", ItemID: 700, Card: tonightItem{Title: "Prior"}}
	available := 150
	req := tonightRequest{MediaTypes: []string{"movie"}, Constraints: tonightConstraints{AvailableMinutes: &available}}
	got, ranked := rankTonightRefined(discovery, nil, nil, true, req, nil, source, "shorter", findTonightDiscoveryItem(discovery, "movie", "700"))
	if got.Status != "ready" || len(ranked) != 3 || ranked[0].Item.ID != "701" || ranked[1].Item.ID != "704" || ranked[2].Item.ID != "705" {
		t.Fatalf("shorter did not require a proven strict runtime or exclude source: %#v", ranked)
	}
	got, ranked = rankTonightRefined(discovery, nil, nil, true, req, nil, source, "less_scary", nil)
	if got.Status != "ready" || len(ranked) != 4 {
		t.Fatalf("less scary should exclude only known Horror: %#v", ranked)
	}
	for _, item := range got.Items {
		if item.ID == "704" || item.Reason != "No Horror genre label; intensity is unknown." {
			t.Fatalf("less-scary result overclaimed or included known Horror: %#v", item)
		}
	}
	got, ranked = rankTonightRefined(discovery, nil, nil, true, req, nil, source, "more_like_this", findTonightDiscoveryItem(discovery, "movie", "700"))
	if got.Status != "ready" || len(ranked) != 5 || ranked[0].Item.ID != "701" || !strings.Contains(got.Items[0].Reason, "verified Drama genre") {
		t.Fatalf("more-like did not prefer verified overlap with fact-based reason: %#v / %#v", got, ranked)
	}
}

func TestTonightRefinementFeedbackReasonPreservesRefinementEvidence(t *testing.T) {
	priorRuntime, shorterRuntime := 112, 90
	priorGenres := []string{"Mystery", "Drama"}
	drama := []string{"Drama"}
	comedy := []string{"Comedy"}
	discovery := discoveryResponse{Sections: []discoverySection{{Type: "movie", Items: []discoveryItem{
		{ID: "700", Type: "movie", Title: "Prior", runtimeMinutes: &priorRuntime, genres: &priorGenres},
		{ID: "701", Type: "movie", Title: "Short drama", runtimeMinutes: &shorterRuntime, genres: &drama},
		{ID: "702", Type: "movie", Title: "Other drama", runtimeMinutes: &priorRuntime, genres: &drama},
		{ID: "703", Type: "movie", Title: "Comedy", runtimeMinutes: &shorterRuntime, genres: &comedy},
		{ID: "706", Type: "movie", Title: "Loved drama", runtimeMinutes: &shorterRuntime, genres: &drama},
	}}}}
	source := &tonightRefinementSource{MediaType: "movie", ItemID: 700, Card: tonightItem{Title: "Prior"}}
	target := findTonightDiscoveryItem(discovery, "movie", "700")
	request := tonightRequest{MediaTypes: []string{"movie"}}
	feedback := []directFeedbackSignal{{MediaType: "movie", ItemID: 706, Action: "loved"}}
	for _, test := range []struct {
		kind   string
		prefix string
	}{
		{kind: "shorter", prefix: "Shorter than Prior using verified runtimes."},
		{kind: "less_scary", prefix: "No Horror genre label; intensity is unknown."},
		{kind: "more_like_this", prefix: "Shares the verified Drama genre with Prior."},
	} {
		t.Run(test.kind, func(t *testing.T) {
			response, _ := rankTonightRefined(discovery, nil, nil, true, request, nil, source, test.kind, target, feedback)
			found := false
			for _, candidate := range response.Items {
				if candidate.ReasonKey != "recommendation.feedback.loved_related" {
					continue
				}
				if !strings.HasPrefix(candidate.Reason, test.prefix+" Related to a title you marked as loved.") {
					t.Fatalf("refinement evidence was lost: %q", candidate.Reason)
				}
				found = true
				break
			}
			if !found {
				t.Fatalf("no returned title carried the Loved feedback boost: %#v", response.Items)
			}
		})
	}
}

func TestRankTonightFeedbackIsSoloOnly(t *testing.T) {
	mystery := []string{"Mystery"}
	comedy := []string{"Comedy"}
	discovery := discoveryResponse{Sections: []discoverySection{{Type: "movie", Items: []discoveryItem{
		{ID: "3", Type: "movie", Title: "Other", genres: &comedy},
		{ID: "2", Type: "movie", Title: "Related", genres: &mystery},
		{ID: "1", Type: "movie", Title: "Loved seed", genres: &mystery},
	}}}}
	feedback := []directFeedbackSignal{{MediaType: "movie", ItemID: 1, Action: "loved"}}
	request := tonightRequest{MediaTypes: []string{"movie"}}
	response, solo := rankTonightRefined(discovery, nil, nil, true, request, nil, nil, "", nil, feedback)
	if len(solo) != 3 || solo[0].Item.ID != "2" || solo[0].ReasonKey != "recommendation.feedback.loved_related" {
		t.Fatalf("solo Tonight did not use related feedback: %#v", solo)
	}
	feedbackReason := "Related to a title you marked as loved."
	if response.Items[0].ReasonKey != "recommendation.feedback.loved_related" || strings.Count(response.Items[0].Reason, feedbackReason) != 1 {
		t.Fatalf("initial solo Tonight feedback reason should appear once: %#v", response.Items[0])
	}
	together := true
	request.Constraints.Together = &together
	_, group := rankTonightRefined(discovery, nil, nil, true, request, nil, nil, "", nil, feedback)
	if len(group) != 3 || group[0].Item.ID != "3" || group[0].ReasonKey != "" {
		t.Fatalf("group Tonight used solo feedback: %#v", group)
	}
}

func intPointer(value int) *int { return &value }

func TestTonightRejectsUnsupportedMoodExplicitly(t *testing.T) {
	h := &Handler{}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/recommendations/tonight", strings.NewReader(`{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","constraints":{"mood":"light"}}`))
	w := httptest.NewRecorder()
	h.Tonight(w, r)
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), `"error":"mood_not_supported"`) {
		t.Fatalf("unsupported mood response = %d %s", w.Code, w.Body.String())
	}
}

func TestTonightRejectsUnsupportedRefinementTextWithStableCode(t *testing.T) {
	body := `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","refine_from":{"impression_id":"a206b092-c109-4f60-9cb4-bd8e33178a90","candidate_impression_id":"30c6b09c-8c8e-49aa-9fd9-af2458b749cf"},"constraints":{"mood":"make it more hopeful"}}`
	w := httptest.NewRecorder()
	(&Handler{}).Tonight(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), `"error":"refinement_not_supported"`) {
		t.Fatalf("unsupported refinement text response = %d %s", w.Code, w.Body.String())
	}
}

func TestTonightGroupPromptRequiresTogetherAndOneSupportedGenre(t *testing.T) {
	base := `{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","constraints":{"together":true,"viewer_count":2,"group_prompt":"  sCiEnCe   FiCtIoN "}}`
	req, err := decodeTonightRequest(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", strings.NewReader(base)))
	if err != nil || req.Constraints.GroupPrompt == nil || *req.Constraints.GroupPrompt != "Science Fiction" {
		t.Fatalf("supported group genre normalization = %#v, %v", req, err)
	}
	for _, test := range []struct{ body, privateText string }{
		{`{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","constraints":{"group_prompt":"mystery"}}`, "mystery"},
		{`{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","constraints":{"together":true,"viewer_count":2,"group_prompt":"something everyone might enjoy"}}`, "something everyone might enjoy"},
		{`{"request_id":"2d0a673e-e0bc-4a98-9b1e-1742346f16fd","constraints":{"together":true,"viewer_count":2,"group_prompt":"mystery and comedy"}}`, "mystery and comedy"},
	} {
		if _, err := decodeTonightRequest(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.body))); err == nil {
			t.Fatalf("invalid group prompt was accepted: %s", test.body)
		}
		w := httptest.NewRecorder()
		(&Handler{}).Tonight(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(test.body)))
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error":"invalid_request"`) || strings.Contains(w.Body.String(), test.privateText) {
			t.Fatalf("invalid group prompt response = %d %s", w.Code, w.Body.String())
		}
	}
	refined := tonightRequest{RefineFrom: &tonightRefinement{}, Constraints: tonightConstraints{GroupPrompt: tonightStringPointer("Mystery")}}
	if err := validateEffectiveTonightControls(refined); err == nil {
		t.Fatal("group prompt was accepted after effective refinement controls left together mode")
	}
}

func TestRankTonightUsesVerifiedGroupGenreAsSoftPreference(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	comedy, mystery := []string{"Comedy"}, []string{"Mystery"}
	discovery := discoveryResponse{Source: "SIMKL", UpdatedAt: now, Sections: []discoverySection{{Type: "movie", Items: []discoveryItem{
		{ID: "810", Type: "movie", Title: "Comedy pick", URL: "https://simkl.com/movies/810/comedy", genres: &comedy},
		{ID: "811", Type: "movie", Title: "Mystery pick", URL: "https://simkl.com/movies/811/mystery", genres: &mystery},
		{ID: "812", Type: "movie", Title: "Unknown genres", URL: "https://simkl.com/movies/812/unknown"},
	}}}}
	prompt := "Mystery"
	req := tonightRequest{Constraints: tonightConstraints{Together: tonightBoolPointer(true), GroupPrompt: &prompt}}
	got, ranked := rankTonight(discovery, nil, nil, true, req, nil)
	if got.Status != "ready" || len(ranked) != 3 || ranked[0].Item.ID != "811" {
		t.Fatalf("genre match did not rank first while retaining other candidates: %#v / %#v", got, ranked)
	}
	if got.Items[0].ReasonKey != "group_genre_fit" || !strings.Contains(got.Items[0].Reason, "verified Mystery genre") || !equalTonightStrings(got.Items[0].EvidenceIDs, []string{"simkl:movie:811:genre:mystery"}) {
		t.Fatalf("group fit did not return verified reason and evidence: %#v", got.Items[0])
	}
	prompt = "Action"
	req.Constraints.GroupPrompt = &prompt
	got, ranked = rankTonight(discovery, nil, nil, true, req, nil)
	if got.Status != "ready" || len(ranked) != 3 || got.Items[0].ReasonKey == "group_genre_fit" || strings.Contains(got.Items[0].Reason, "Action") {
		t.Fatalf("unmatched soft preference fabricated a genre match or fit: %#v / %#v", got, ranked)
	}
	limits := []string{"violence"}
	req.Constraints.ContentLimits = limits
	got, ranked = rankTonight(discovery, nil, nil, true, req, nil)
	if got.Status != "no_fit" || len(ranked) != 0 || !containsString(got.NoFitAxes, "content_limits") {
		t.Fatalf("unknown content facts should still fail closed: %#v / %#v", got, ranked)
	}
}

func tonightStringPointer(value string) *string { return &value }

func TestTonightFingerprintIsStableAndDomainSeparated(t *testing.T) {
	value := tonightRequest{RequestID: "2d0a673e-e0bc-4a98-9b1e-1742346f16fd"}
	first, err := tonightFingerprint(strings.Repeat("k", 32), "request", value)
	if err != nil {
		t.Fatal(err)
	}
	second, err := tonightFingerprint(strings.Repeat("k", 32), "request", value)
	if err != nil {
		t.Fatal(err)
	}
	taste, err := tonightFingerprint(strings.Repeat("k", 32), "taste", value)
	if err != nil {
		t.Fatal(err)
	}
	if !hmac.Equal(first, second) || hmac.Equal(first, taste) || len(first) != 32 {
		t.Fatalf("fingerprints not stable/domain-separated: first=%x second=%x taste=%x", first, second, taste)
	}
	withPrompt := tonightRequest{RequestID: "2d0a673e-e0bc-4a98-9b1e-1742346f16fd", Constraints: tonightConstraints{GroupPrompt: tonightStringPointer("Mystery")}}
	group, err := tonightFingerprint(strings.Repeat("k", 32), "request", withPrompt)
	if err != nil {
		t.Fatal(err)
	}
	if hmac.Equal(first, group) {
		t.Fatal("request fingerprint did not cover group prompt")
	}
}
