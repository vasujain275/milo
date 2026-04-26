package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/discover"
	"github.com/vasujain275/milo/internal/entities"
	"github.com/vasujain275/milo/internal/profile"
	"github.com/vasujain275/milo/internal/recommendation"
	"github.com/vasujain275/milo/internal/tmdb"
	"github.com/vasujain275/milo/internal/watchhistory"
	"github.com/vasujain275/milo/internal/watchlist"
	"gopkg.in/yaml.v3"
)

type fakeFeedProvider struct {
	feed *discover.FeedResponse
	err  error
}

func (f fakeFeedProvider) GetFeed(context.Context) (*discover.FeedResponse, error) {
	return f.feed, f.err
}

type fakeTitleSearcher struct {
	query     string
	titleType *string
	limit     int32
	items     []entities.UnifiedTitle
	err       error
}

func (f *fakeTitleSearcher) SearchTitles(_ context.Context, query string, titleType *string, limit int32) ([]entities.UnifiedTitle, error) {
	f.query = query
	f.titleType = titleType
	f.limit = limit
	return f.items, f.err
}

type fakeTitleDetailer struct {
	id     uuid.UUID
	detail *entities.TitleDetail
	err    error
}

func (f *fakeTitleDetailer) GetTitleDetailByID(_ context.Context, id uuid.UUID) (*entities.TitleDetail, error) {
	f.id = id
	return f.detail, f.err
}

type fakeRecommendationFeedBuilder struct {
	userID   uuid.UUID
	sections []recommendation.Section
	err      error
	calls    int
}

type fakeUserProfiler struct {
	userID uuid.UUID
	resp   *profile.ProfileResponse
	err    error
}

func (f *fakeUserProfiler) GetProfile(_ context.Context, userID uuid.UUID) (*profile.ProfileResponse, error) {
	f.userID = userID
	return f.resp, f.err
}

type fakeWatchHistoryReader struct {
	userID  uuid.UUID
	filters watchhistory.HistoryFilters
	items   []watchhistory.WatchEntry
	err     error
	calls   int
}

func (f *fakeWatchHistoryReader) GetHistory(_ context.Context, userID uuid.UUID, filters watchhistory.HistoryFilters) ([]watchhistory.WatchEntry, error) {
	f.calls++
	f.userID = userID
	f.filters = filters
	return f.items, f.err
}

type fakeWatchlistReader struct {
	userID uuid.UUID
	items  []watchlist.Entry
	err    error
	calls  int
}

func (f *fakeWatchlistReader) GetWatchlist(_ context.Context, userID uuid.UUID) ([]watchlist.Entry, error) {
	f.calls++
	f.userID = userID
	return f.items, f.err
}

type fakeTMDBClient struct {
	searchReq     tmdb.SearchRequest
	titleReq      tmdb.TitleRequest
	personReq     tmdb.PersonRequest
	findReq       tmdb.ExternalIDRequest
	watchReq      tmdb.WatchProviderRequest
	relatedReq    tmdb.RelatedRequest
	discoverReq   tmdb.DiscoverRequest
	referenceReq  tmdb.ReferenceRequest
	searchResp    *tmdb.SearchResponse
	titleResp     *tmdb.TitleDetails
	personResp    *tmdb.PersonDetails
	findResp      *tmdb.FindResults
	watchResp     *tmdb.WatchProviderResults
	relatedResp   *tmdb.TitlePage
	discoverResp  *tmdb.TitlePage
	referenceResp *tmdb.ReferenceData
	err           error
}

func (f *fakeTMDBClient) GetPopularMoviesByGenre(context.Context, int) ([]tmdb.Movie, error) {
	return nil, nil
}
func (f *fakeTMDBClient) GetPopularTVShowsByGenre(context.Context, int) ([]tmdb.TVShow, error) {
	return nil, nil
}
func (f *fakeTMDBClient) GetPopularAnime(context.Context) ([]tmdb.TVShow, error) { return nil, nil }
func (f *fakeTMDBClient) GetMovieByID(context.Context, int) (*tmdb.MovieDetails, error) {
	return nil, nil
}
func (f *fakeTMDBClient) GetTVShowByID(context.Context, int) (*tmdb.TVShowDetails, error) {
	return nil, nil
}

func (f *fakeTMDBClient) Search(_ context.Context, req tmdb.SearchRequest) (*tmdb.SearchResponse, error) {
	f.searchReq = req
	return f.searchResp, f.err
}

func (f *fakeTMDBClient) GetTitle(_ context.Context, req tmdb.TitleRequest) (*tmdb.TitleDetails, error) {
	f.titleReq = req
	return f.titleResp, f.err
}

func (f *fakeTMDBClient) GetPerson(_ context.Context, req tmdb.PersonRequest) (*tmdb.PersonDetails, error) {
	f.personReq = req
	return f.personResp, f.err
}

func (f *fakeTMDBClient) FindExternalID(_ context.Context, req tmdb.ExternalIDRequest) (*tmdb.FindResults, error) {
	f.findReq = req
	return f.findResp, f.err
}

func (f *fakeTMDBClient) GetWatchProviders(_ context.Context, req tmdb.WatchProviderRequest) (*tmdb.WatchProviderResults, error) {
	f.watchReq = req
	return f.watchResp, f.err
}

func (f *fakeTMDBClient) GetRelatedTitles(_ context.Context, req tmdb.RelatedRequest) (*tmdb.TitlePage, error) {
	f.relatedReq = req
	return f.relatedResp, f.err
}

func (f *fakeTMDBClient) DiscoverTitles(_ context.Context, req tmdb.DiscoverRequest) (*tmdb.TitlePage, error) {
	f.discoverReq = req
	return f.discoverResp, f.err
}

func (f *fakeTMDBClient) GetReferenceData(_ context.Context, req tmdb.ReferenceRequest) (*tmdb.ReferenceData, error) {
	f.referenceReq = req
	return f.referenceResp, f.err
}

func makeTMDBSearchResults(prefix string, n int) []tmdb.SearchResult {
	items := make([]tmdb.SearchResult, 0, n)
	for i := 0; i < n; i++ {
		items = append(items, tmdb.SearchResult{ID: i + 1, Title: fmt.Sprintf("%s-%d", prefix, i+1)})
	}
	return items
}

func makeTMDBTitlePage(prefix string, n int) *tmdb.TitlePage {
	return &tmdb.TitlePage{Page: 1, TotalPages: 1, TotalResults: n, Results: makeTMDBSearchResults(prefix, n)}
}

func makeTMDBCredits(prefix string, n int) []tmdb.CreditPerson {
	items := make([]tmdb.CreditPerson, 0, n)
	for i := 0; i < n; i++ {
		items = append(items, tmdb.CreditPerson{ID: i + 1, Name: fmt.Sprintf("%s-%d", prefix, i+1), Job: fmt.Sprintf("job-%d", i+1)})
	}
	return items
}

func makeTMDBVideos(prefix string, n int) *tmdb.VideoCollection {
	items := make([]tmdb.Video, 0, n)
	for i := 0; i < n; i++ {
		items = append(items, tmdb.Video{ID: fmt.Sprintf("%s-%d", prefix, i+1), Name: fmt.Sprintf("%s video %d", prefix, i+1)})
	}
	return &tmdb.VideoCollection{Results: items}
}

func makeTMDBImages(prefix string, n int) *tmdb.ImageCollection {
	items := make([]tmdb.Image, 0, n)
	for i := 0; i < n; i++ {
		items = append(items, tmdb.Image{FilePath: fmt.Sprintf("/%s-%d.jpg", prefix, i+1)})
	}
	return &tmdb.ImageCollection{Backdrops: append([]tmdb.Image(nil), items...), Logos: append([]tmdb.Image(nil), items...), Posters: append([]tmdb.Image(nil), items...), Profiles: append([]tmdb.Image(nil), items...), Stills: append([]tmdb.Image(nil), items...)}
}

func makeTMDBReferenceData() *tmdb.ReferenceData {
	return &tmdb.ReferenceData{
		Genres: []tmdb.Genre{{ID: 1, Name: "Drama"}, {ID: 2, Name: "Comedy"}, {ID: 3, Name: "Action"}},
		Images: &tmdb.ConfigurationImages{
			BaseURL:       "https://image.tmdb.org/t/p/",
			SecureBaseURL: "https://image.tmdb.org/t/p/",
			BackdropSizes: []string{"w1", "w2", "w3"},
			LogoSizes:     []string{"w1", "w2", "w3"},
			PosterSizes:   []string{"w1", "w2", "w3"},
			ProfileSizes:  []string{"w1", "w2", "w3"},
			StillSizes:    []string{"w1", "w2", "w3"},
		},
		ChangeKeys: []string{"title", "overview", "poster"},
	}
}

func (f *fakeRecommendationFeedBuilder) BuildFeed(_ context.Context, userID uuid.UUID) ([]recommendation.Section, error) {
	f.calls++
	f.userID = userID
	return f.sections, f.err
}

func TestGetDiscoverFeedToolSuccess(t *testing.T) {
	want := &discover.FeedResponse{FeedID: "feed-1", Sections: []discover.Section{{SectionID: "section-1"}}}
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{FeedProvider: fakeFeedProvider{feed: want}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, ok := reg.Get("get_discover_feed")
	if !ok {
		t.Fatal("tool not registered")
	}

	got, err := tool.Execute(context.Background(), json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	var decoded discover.FeedResponse
	if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}
	if decoded.FeedID != want.FeedID || len(decoded.Sections) != 1 || decoded.Sections[0].SectionID != "section-1" {
		t.Fatalf("decoded output = %+v", decoded)
	}
}

func TestGetDiscoverFeedToolPropagatesError(t *testing.T) {
	wantErr := errors.New("boom")
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{FeedProvider: fakeFeedProvider{err: wantErr}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("get_discover_feed")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{}`)); !errors.Is(err, wantErr) {
		t.Fatalf("Execute() error = %v, want %v", err, wantErr)
	}
}

func TestSearchTitlesToolValidatesAndClampsInput(t *testing.T) {
	searcher := &fakeTitleSearcher{items: []entities.UnifiedTitle{{ID: "1", CanonicalName: "Inception"}}}
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{TitleSearcher: searcher})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("search_titles")

	got, err := tool.Execute(context.Background(), json.RawMessage(`{"query":"  inception  ","title_type":"movie","limit":99}`))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if searcher.query != "inception" {
		t.Fatalf("query = %q, want trimmed query", searcher.query)
	}
	if searcher.titleType == nil || *searcher.titleType != entities.TitleTypeMovie {
		t.Fatalf("titleType = %#v, want movie", searcher.titleType)
	}
	if searcher.limit != 20 {
		t.Fatalf("limit = %d, want clamped limit 20", searcher.limit)
	}
	var decoded struct {
		Items []entities.UnifiedTitle `yaml:"items"`
	}
	if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}
	if len(decoded.Items) != 1 || decoded.Items[0].ID != "1" || decoded.Items[0].CanonicalName != "Inception" {
		t.Fatalf("decoded output = %+v", decoded)
	}
}

func TestSearchTitlesToolRejectsInvalidInput(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{TitleSearcher: &fakeTitleSearcher{}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("search_titles")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"query":"","title_type":"bad"}`)); err == nil {
		t.Fatal("Execute() error = nil, want validation error")
	}
}

func TestGetRecommendationFeedToolSuccessAndTrimsCards(t *testing.T) {
	userID := uuid.New()
	builder := &fakeRecommendationFeedBuilder{sections: []recommendation.Section{{
		SectionID: "section-1",
		Title:     "Top Picks",
		Narration: "A few strong matches.",
		Cards:     []recommendation.Card{{UnifiedTitleID: "1", TitleType: "movie", CanonicalName: "One"}, {UnifiedTitleID: "2", TitleType: "movie", CanonicalName: "Two"}, {UnifiedTitleID: "3", TitleType: "movie", CanonicalName: "Three"}, {UnifiedTitleID: "4", TitleType: "movie", CanonicalName: "Four"}},
	}}}
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{RecommendationFeedBuilder: builder})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, ok := reg.Get("get_recommendation_feed")
	if !ok {
		t.Fatal("tool not registered")
	}

	got, err := tool.Execute(auth.WithUserID(context.Background(), userID), json.RawMessage(`{"limit_per_section":2}`))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if builder.calls != 1 {
		t.Fatalf("calls = %d, want 1", builder.calls)
	}
	if builder.userID != userID {
		t.Fatalf("userID = %s, want %s", builder.userID, userID)
	}
	var decoded struct {
		Sections []struct {
			SectionID string `yaml:"section_id"`
			Title     string `yaml:"title"`
			Narration string `yaml:"narration"`
			Cards     []struct {
				UnifiedTitleID string `yaml:"unified_title_id"`
			} `yaml:"cards"`
		} `yaml:"sections"`
	}
	if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}
	if len(decoded.Sections) != 1 || len(decoded.Sections[0].Cards) != 2 {
		t.Fatalf("decoded output = %+v", decoded)
	}
}

func TestGetRecommendationFeedToolMissingAuth(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{RecommendationFeedBuilder: &fakeRecommendationFeedBuilder{}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("get_recommendation_feed")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{}`)); err == nil {
		t.Fatal("Execute() error = nil, want auth error")
	}
}

func TestGetRecommendationFeedToolClampsLimit(t *testing.T) {
	builder := &fakeRecommendationFeedBuilder{sections: []recommendation.Section{{
		SectionID: "section-1",
		Title:     "Top Picks",
		Cards:     []recommendation.Card{{UnifiedTitleID: "1"}, {UnifiedTitleID: "2"}, {UnifiedTitleID: "3"}, {UnifiedTitleID: "4"}, {UnifiedTitleID: "5"}, {UnifiedTitleID: "6"}},
	}}}
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{RecommendationFeedBuilder: builder})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("get_recommendation_feed")
	got, err := tool.Execute(auth.WithUserID(context.Background(), uuid.New()), json.RawMessage(`{"limit_per_section":99}`))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	var decoded struct {
		Sections []struct {
			Cards []struct {
				UnifiedTitleID string `yaml:"unified_title_id"`
			} `yaml:"cards"`
		} `yaml:"sections"`
	}
	if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}
	if len(decoded.Sections) != 1 || len(decoded.Sections[0].Cards) != 5 {
		t.Fatalf("decoded output = %+v", decoded)
	}
}

func TestGetRecommendationFeedToolPropagatesError(t *testing.T) {
	wantErr := errors.New("boom")
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{RecommendationFeedBuilder: &fakeRecommendationFeedBuilder{err: wantErr}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("get_recommendation_feed")
	if _, err := tool.Execute(auth.WithUserID(context.Background(), uuid.New()), json.RawMessage(`{}`)); !errors.Is(err, wantErr) {
		t.Fatalf("Execute() error = %v, want %v", err, wantErr)
	}
}

func TestExplainRecommendationToolSuccess(t *testing.T) {
	userID := uuid.New()
	targetID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	builder := &fakeRecommendationFeedBuilder{sections: []recommendation.Section{
		{
			SectionID: "section-1",
			Title:     "Warm Up",
			Narration: "Other picks.",
			Cards:     []recommendation.Card{{UnifiedTitleID: uuid.New().String(), TitleType: "movie", CanonicalName: "Other", ShortRationale: "Other reason."}},
		},
		{
			SectionID: "section-2",
			Title:     "Because you liked similar stories",
			Narration: "Based on your recent watches.",
			Cards: []recommendation.Card{{
				UnifiedTitleID:   targetID.String(),
				TitleType:        "movie",
				CanonicalName:    "Inception",
				Year:             2010,
				ShortRationale:   "Mind-bending sci-fi with strong momentum.",
				MatchedSignals:   []string{"mind-bending", "sci-fi"},
				AvailableActions: []string{"add_to_watchlist", "more_like_this"},
			}},
		},
	}}
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{RecommendationFeedBuilder: builder})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, ok := reg.Get("explain_recommendation")
	if !ok {
		t.Fatal("tool not registered")
	}

	got, err := tool.Execute(auth.WithUserID(context.Background(), userID), json.RawMessage(`{"unified_title_id":"550e8400-e29b-41d4-a716-446655440000"}`))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if builder.calls != 1 {
		t.Fatalf("calls = %d, want 1", builder.calls)
	}
	if builder.userID != userID {
		t.Fatalf("userID = %s, want %s", builder.userID, userID)
	}
	var decoded struct {
		UnifiedTitleID   string   `yaml:"unified_title_id"`
		CanonicalName    string   `yaml:"canonical_name"`
		TitleType        string   `yaml:"title_type"`
		Year             int      `yaml:"year"`
		SectionID        string   `yaml:"section_id"`
		SectionTitle     string   `yaml:"section_title"`
		SectionNarration string   `yaml:"section_narration"`
		ShortRationale   string   `yaml:"short_rationale"`
		MatchedSignals   []string `yaml:"matched_signals"`
		AvailableActions []string `yaml:"available_actions"`
	}
	if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}
	if decoded.UnifiedTitleID != targetID.String() || decoded.CanonicalName != "Inception" || decoded.TitleType != "movie" || decoded.Year != 2010 {
		t.Fatalf("decoded output = %+v", decoded)
	}
	if decoded.SectionID != "section-2" || decoded.SectionTitle != "Because you liked similar stories" || decoded.SectionNarration != "Based on your recent watches." {
		t.Fatalf("decoded section output = %+v", decoded)
	}
	if decoded.ShortRationale != "Mind-bending sci-fi with strong momentum." {
		t.Fatalf("decoded rationale = %+v", decoded)
	}
	if got, want := decoded.MatchedSignals, []string{"mind-bending", "sci-fi"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("matched_signals = %#v, want %#v", got, want)
	}
	if got, want := decoded.AvailableActions, []string{"add_to_watchlist", "more_like_this"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("available_actions = %#v, want %#v", got, want)
	}
}

func TestExplainRecommendationToolRejectsInvalidUUID(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{RecommendationFeedBuilder: &fakeRecommendationFeedBuilder{}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("explain_recommendation")
	if _, err := tool.Execute(auth.WithUserID(context.Background(), uuid.New()), json.RawMessage(`{"unified_title_id":"not-a-uuid"}`)); err == nil {
		t.Fatal("Execute() error = nil, want validation error")
	}
}

func TestExplainRecommendationToolMissingAuth(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{RecommendationFeedBuilder: &fakeRecommendationFeedBuilder{}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("explain_recommendation")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"unified_title_id":"550e8400-e29b-41d4-a716-446655440000"}`)); err == nil {
		t.Fatal("Execute() error = nil, want auth error")
	}
}

func TestExplainRecommendationToolNotFound(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{RecommendationFeedBuilder: &fakeRecommendationFeedBuilder{sections: []recommendation.Section{{SectionID: "section-1", Cards: []recommendation.Card{{UnifiedTitleID: uuid.New().String()}}}}}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("explain_recommendation")
	if _, err := tool.Execute(auth.WithUserID(context.Background(), uuid.New()), json.RawMessage(`{"unified_title_id":"550e8400-e29b-41d4-a716-446655440000"}`)); err == nil || err.Error() != "recommendation not found for title: 550e8400-e29b-41d4-a716-446655440000" {
		t.Fatalf("Execute() error = %v, want not found error", err)
	}
}

func TestExplainRecommendationToolPropagatesError(t *testing.T) {
	wantErr := errors.New("boom")
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{RecommendationFeedBuilder: &fakeRecommendationFeedBuilder{err: wantErr}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("explain_recommendation")
	if _, err := tool.Execute(auth.WithUserID(context.Background(), uuid.New()), json.RawMessage(`{"unified_title_id":"550e8400-e29b-41d4-a716-446655440000"}`)); !errors.Is(err, wantErr) {
		t.Fatalf("Execute() error = %v, want %v", err, wantErr)
	}
}

func TestExplainRecommendationToolRegistered(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	if _, ok := reg.Get("explain_recommendation"); !ok {
		t.Fatal("tool not registered")
	}
}

func TestGetTitleDetailsToolSuccess(t *testing.T) {
	id := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	detail := &entities.TitleDetail{ID: id.String(), CanonicalName: "Inception", TitleType: entities.TitleTypeMovie}
	detailer := &fakeTitleDetailer{detail: detail}
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{TitleDetailer: detailer})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("get_title_details")

	got, err := tool.Execute(context.Background(), json.RawMessage(`{"unified_title_id":"550e8400-e29b-41d4-a716-446655440000"}`))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if detailer.id != id {
		t.Fatalf("id = %s, want %s", detailer.id, id)
	}
	var decoded entities.TitleDetail
	if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}
	if decoded.ID != id.String() || decoded.CanonicalName != "Inception" || decoded.TitleType != entities.TitleTypeMovie {
		t.Fatalf("decoded output = %+v", decoded)
	}
}

func TestGetTitleDetailsToolRejectsInvalidUUID(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{TitleDetailer: &fakeTitleDetailer{}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("get_title_details")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"unified_title_id":"not-a-uuid"}`)); err == nil {
		t.Fatal("Execute() error = nil, want validation error")
	}
}

func TestSearchTitlesToolPropagatesError(t *testing.T) {
	wantErr := errors.New("boom")
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{TitleSearcher: &fakeTitleSearcher{err: wantErr}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("search_titles")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"query":"inception"}`)); !errors.Is(err, wantErr) {
		t.Fatalf("Execute() error = %v, want %v", err, wantErr)
	}
}

func TestGetUserProfileToolSuccess(t *testing.T) {
	userID := uuid.New()
	want := &profile.ProfileResponse{User: profile.UserProfile{ID: userID.String(), Email: "user@example.com", Name: "User"}}
	profiler := &fakeUserProfiler{resp: want}
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{UserProfiler: profiler})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, ok := reg.Get("get_user_profile")
	if !ok {
		t.Fatal("tool not registered")
	}

	got, err := tool.Execute(auth.WithUserID(context.Background(), userID), json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if profiler.userID != userID {
		t.Fatalf("userID = %s, want %s", profiler.userID, userID)
	}
	var decoded profile.ProfileResponse
	if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}
	if decoded.User.ID != want.User.ID || decoded.User.Email != want.User.Email || decoded.User.Name != want.User.Name {
		t.Fatalf("decoded output = %+v", decoded)
	}
}

func TestGetUserProfileToolMissingAuth(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{UserProfiler: &fakeUserProfiler{}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("get_user_profile")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{}`)); err == nil {
		t.Fatal("Execute() error = nil, want auth error")
	}
}

func TestGetUserProfileToolPropagatesError(t *testing.T) {
	wantErr := errors.New("boom")
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{UserProfiler: &fakeUserProfiler{err: wantErr}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("get_user_profile")
	if _, err := tool.Execute(auth.WithUserID(context.Background(), uuid.New()), json.RawMessage(`{}`)); !errors.Is(err, wantErr) {
		t.Fatalf("Execute() error = %v, want %v", err, wantErr)
	}
}

func TestGetWatchHistoryToolSuccess(t *testing.T) {
	userID := uuid.New()
	now := time.Now().UTC().Format(time.RFC3339)
	reader := &fakeWatchHistoryReader{items: []watchhistory.WatchEntry{{ID: "entry-1", TitleID: "title-1", TitleName: "Inception", TitleType: "movie", Status: "completed", Progress: 10, Source: "manual_ui", CreatedAt: now, UpdatedAt: now}}}
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{WatchHistoryReader: reader})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, ok := reg.Get("get_watch_history")
	if !ok {
		t.Fatal("tool not registered")
	}

	got, err := tool.Execute(auth.WithUserID(context.Background(), userID), json.RawMessage(`{"status":"completed","limit":25,"offset":7}`))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if reader.calls != 1 {
		t.Fatalf("calls = %d, want 1", reader.calls)
	}
	if reader.userID != userID {
		t.Fatalf("userID = %s, want %s", reader.userID, userID)
	}
	if reader.filters.Status == nil || *reader.filters.Status != "completed" {
		t.Fatalf("status = %#v, want completed", reader.filters.Status)
	}
	if reader.filters.Limit != 20 {
		t.Fatalf("limit = %d, want 20", reader.filters.Limit)
	}
	if reader.filters.Offset != 7 {
		t.Fatalf("offset = %d, want 7", reader.filters.Offset)
	}
	var decoded struct {
		Items []watchhistory.WatchEntry `yaml:"items"`
	}
	if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}
	if len(decoded.Items) != 1 || decoded.Items[0].ID != "entry-1" || decoded.Items[0].Status != "completed" {
		t.Fatalf("decoded output = %+v", decoded)
	}
}

func TestGetWatchHistoryToolMissingAuth(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{WatchHistoryReader: &fakeWatchHistoryReader{}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("get_watch_history")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{}`)); err == nil {
		t.Fatal("Execute() error = nil, want auth error")
	}
}

func TestGetWatchHistoryToolRejectsInvalidStatus(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{WatchHistoryReader: &fakeWatchHistoryReader{}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("get_watch_history")
	if _, err := tool.Execute(auth.WithUserID(context.Background(), uuid.New()), json.RawMessage(`{"status":"invalid"}`)); err == nil {
		t.Fatal("Execute() error = nil, want validation error")
	}
}

func TestGetWatchHistoryToolPropagatesError(t *testing.T) {
	wantErr := errors.New("boom")
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{WatchHistoryReader: &fakeWatchHistoryReader{err: wantErr}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("get_watch_history")
	if _, err := tool.Execute(auth.WithUserID(context.Background(), uuid.New()), json.RawMessage(`{}`)); !errors.Is(err, wantErr) {
		t.Fatalf("Execute() error = %v, want %v", err, wantErr)
	}
}

func TestGetWatchlistToolSuccess(t *testing.T) {
	userID := uuid.New()
	want := []watchlist.Entry{{ID: "entry-1", UnifiedTitleID: "title-1", TitleName: "Inception", TitleType: entities.TitleTypeMovie, Priority: 9, Source: "recommendation", AddedAt: "2026-01-02T03:04:05Z", CreatedAt: "2026-01-02T03:04:05Z", UpdatedAt: "2026-01-02T03:04:05Z"}}
	reader := &fakeWatchlistReader{items: want}
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{WatchlistReader: reader})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, ok := reg.Get("get_watchlist")
	if !ok {
		t.Fatal("tool not registered")
	}

	got, err := tool.Execute(auth.WithUserID(context.Background(), userID), json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if reader.calls != 1 {
		t.Fatalf("calls = %d, want 1", reader.calls)
	}
	if reader.userID != userID {
		t.Fatalf("userID = %s, want %s", reader.userID, userID)
	}
	var decoded struct {
		Items []watchlist.Entry `yaml:"items"`
	}
	if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("yaml.Unmarshal() error = %v", err)
	}
	if len(decoded.Items) != 1 || decoded.Items[0].UnifiedTitleID != want[0].UnifiedTitleID || decoded.Items[0].TitleName != want[0].TitleName {
		t.Fatalf("decoded output = %+v", decoded)
	}
}

func TestGetWatchlistToolMissingAuth(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{WatchlistReader: &fakeWatchlistReader{}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("get_watchlist")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{}`)); err == nil {
		t.Fatal("Execute() error = nil, want auth error")
	}
}

func TestGetWatchlistToolPropagatesError(t *testing.T) {
	wantErr := errors.New("boom")
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{WatchlistReader: &fakeWatchlistReader{err: wantErr}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("get_watchlist")
	if _, err := tool.Execute(auth.WithUserID(context.Background(), uuid.New()), json.RawMessage(`{}`)); !errors.Is(err, wantErr) {
		t.Fatalf("Execute() error = %v, want %v", err, wantErr)
	}
}

func TestGetWatchlistToolRegistered(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	if _, ok := reg.Get("get_watchlist"); !ok {
		t.Fatal("tool not registered")
	}
}

func TestReadOnlyRegistryIncludesPersonalContextTools(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	for _, name := range []string{"get_user_profile", "get_watch_history"} {
		if _, ok := reg.Get(name); !ok {
			t.Fatalf("tool %q not registered", name)
		}
	}
}

func TestReadOnlyRegistryIncludesTMDBTools(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	for _, name := range []string{
		"tmdb_search",
		"tmdb_get_title",
		"tmdb_get_person",
		"tmdb_find_external_id",
		"tmdb_get_watch_providers",
		"tmdb_get_related_titles",
		"tmdb_discover_titles",
		"tmdb_get_reference_data",
	} {
		if _, ok := reg.Get(name); !ok {
			t.Fatalf("tool %q not registered", name)
		}
	}
}

func TestTMDBReadOnlyToolsSuccess(t *testing.T) {
	t.Run("tmdb_search", func(t *testing.T) {
		client := &fakeTMDBClient{searchResp: &tmdb.SearchResponse{Page: 2, TotalPages: 3, TotalResults: 30, Results: []tmdb.SearchResult{{ID: 1, Title: "One"}, {ID: 2, Title: "Two"}}}}
		reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{TMDBClient: client})
		if err != nil {
			t.Fatalf("NewReadOnlyRegistry() error = %v", err)
		}
		tool, _ := reg.Get("tmdb_search")
		got, err := tool.Execute(context.Background(), json.RawMessage(`{"query":" star ","media_type":"multi","year":1999,"page":2,"limit":1}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if client.searchReq.Query != "star" || client.searchReq.MediaType != tmdb.MediaTypeMulti || client.searchReq.Page != 2 || client.searchReq.Language != "en-US" || !client.searchReq.IncludeAdult || client.searchReq.Year == nil || *client.searchReq.Year != 1999 {
			t.Fatalf("search req = %+v", client.searchReq)
		}
		var decoded tmdb.SearchResponse
		if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
			t.Fatalf("yaml.Unmarshal() error = %v", err)
		}
		if len(decoded.Results) != 1 || decoded.Results[0].Title != "One" {
			t.Fatalf("decoded output = %+v", decoded)
		}
	})

	t.Run("tmdb_get_title", func(t *testing.T) {
		title := &tmdb.TitleDetails{
			ID:              42,
			Title:           "The Answer",
			Credits:         &tmdb.CreditCollection{Cast: makeTMDBCredits("cast", 20), Crew: makeTMDBCredits("crew", 20)},
			Videos:          makeTMDBVideos("video", 12),
			Images:          makeTMDBImages("image", 12),
			Recommendations: makeTMDBTitlePage("rec", 12),
			Similar:         makeTMDBTitlePage("sim", 12),
		}
		client := &fakeTMDBClient{titleResp: title}
		reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{TMDBClient: client})
		if err != nil {
			t.Fatalf("NewReadOnlyRegistry() error = %v", err)
		}
		tool, _ := reg.Get("tmdb_get_title")
		got, err := tool.Execute(context.Background(), json.RawMessage(`{"media_type":"movie","id":42,"include":["videos","credits"]}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if client.titleReq.MediaType != tmdb.MediaTypeMovie || client.titleReq.ID != 42 || client.titleReq.Language != "en-US" || client.titleReq.Region != "US" {
			t.Fatalf("title req = %+v", client.titleReq)
		}
		if got, want := client.titleReq.Include, []string{"credits", "videos"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Fatalf("title include = %#v, want %#v", client.titleReq.Include, want)
		}
		var decoded tmdb.TitleDetails
		if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
			t.Fatalf("yaml.Unmarshal() error = %v", err)
		}
		if len(decoded.Credits.Cast) != 15 || len(decoded.Credits.Crew) != 15 || len(decoded.Videos.Results) != 10 || len(decoded.Images.Backdrops) != 10 || len(decoded.Recommendations.Results) != 10 || len(decoded.Similar.Results) != 10 {
			t.Fatalf("decoded output = %+v", decoded)
		}
	})

	t.Run("tmdb_get_person", func(t *testing.T) {
		person := &tmdb.PersonDetails{
			ID:              9,
			Name:            "Person Nine",
			CombinedCredits: &tmdb.CreditCollection{Cast: makeTMDBCredits("cast", 20), Crew: makeTMDBCredits("crew", 20)},
			MovieCredits:    makeTMDBTitlePage("movie", 12),
			TVCredits:       makeTMDBTitlePage("tv", 12),
			Images:          makeTMDBImages("person", 12),
		}
		client := &fakeTMDBClient{personResp: person}
		reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{TMDBClient: client})
		if err != nil {
			t.Fatalf("NewReadOnlyRegistry() error = %v", err)
		}
		tool, _ := reg.Get("tmdb_get_person")
		got, err := tool.Execute(context.Background(), json.RawMessage(`{"id":9,"include":["images","combined_credits"]}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if client.personReq.ID != 9 || client.personReq.Language != "en-US" {
			t.Fatalf("person req = %+v", client.personReq)
		}
		if got, want := client.personReq.Include, []string{"combined_credits", "images"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Fatalf("person include = %#v, want %#v", client.personReq.Include, want)
		}
		var decoded tmdb.PersonDetails
		if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
			t.Fatalf("yaml.Unmarshal() error = %v", err)
		}
		if len(decoded.CombinedCredits.Cast) != 15 || len(decoded.CombinedCredits.Crew) != 15 || len(decoded.MovieCredits.Results) != 10 || len(decoded.TVCredits.Results) != 10 || len(decoded.Images.Profiles) != 10 {
			t.Fatalf("decoded output = %+v", decoded)
		}
	})

	t.Run("tmdb_find_external_id", func(t *testing.T) {
		client := &fakeTMDBClient{findResp: &tmdb.FindResults{MovieResults: makeTMDBSearchResults("movie", 2), TVResults: makeTMDBSearchResults("tv", 2), PersonResults: makeTMDBSearchResults("person", 2)}}
		reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{TMDBClient: client})
		if err != nil {
			t.Fatalf("NewReadOnlyRegistry() error = %v", err)
		}
		tool, _ := reg.Get("tmdb_find_external_id")
		got, err := tool.Execute(context.Background(), json.RawMessage(`{"external_id":"tt123","external_source":"imdb_id","media_type":"movie","limit":1}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if client.findReq.ExternalID != "tt123" || client.findReq.ExternalSource != "imdb_id" || client.findReq.MediaType != tmdb.MediaTypeMovie || client.findReq.Language != "en-US" {
			t.Fatalf("find req = %+v", client.findReq)
		}
		var decoded tmdb.FindResults
		if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
			t.Fatalf("yaml.Unmarshal() error = %v", err)
		}
		if len(decoded.MovieResults) != 1 || len(decoded.TVResults) != 0 || len(decoded.PersonResults) != 0 {
			t.Fatalf("decoded output = %+v", decoded)
		}
	})

	t.Run("tmdb_get_watch_providers", func(t *testing.T) {
		client := &fakeTMDBClient{watchResp: &tmdb.WatchProviderResults{ID: 77, Results: map[string]tmdb.WatchProviderCountry{"US": {Link: "https://example.com", Flatrate: []tmdb.WatchProvider{{ID: 1, ProviderName: "Stream One"}, {ID: 2, ProviderName: "Stream Two"}}}, "CA": {Link: "https://example.ca"}}}}
		reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{TMDBClient: client})
		if err != nil {
			t.Fatalf("NewReadOnlyRegistry() error = %v", err)
		}
		tool, _ := reg.Get("tmdb_get_watch_providers")
		got, err := tool.Execute(context.Background(), json.RawMessage(`{"media_type":"tv","id":77}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if client.watchReq.MediaType != tmdb.MediaTypeTV || client.watchReq.ID != 77 || client.watchReq.Region != "US" {
			t.Fatalf("watch req = %+v", client.watchReq)
		}
		var decoded tmdb.WatchProviderResults
		if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
			t.Fatalf("yaml.Unmarshal() error = %v", err)
		}
		if len(decoded.Results) != 1 || len(decoded.Results["US"].Flatrate) != 2 {
			t.Fatalf("decoded output = %+v", decoded)
		}
	})

	t.Run("tmdb_get_related_titles", func(t *testing.T) {
		client := &fakeTMDBClient{relatedResp: &tmdb.TitlePage{Page: 3, TotalPages: 4, TotalResults: 40, Results: makeTMDBSearchResults("related", 2)}}
		reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{TMDBClient: client})
		if err != nil {
			t.Fatalf("NewReadOnlyRegistry() error = %v", err)
		}
		tool, _ := reg.Get("tmdb_get_related_titles")
		got, err := tool.Execute(context.Background(), json.RawMessage(`{"media_type":"movie","id":42,"relation":"similar","limit":1}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if client.relatedReq.MediaType != tmdb.MediaTypeMovie || client.relatedReq.ID != 42 || client.relatedReq.Relation != "similar" || client.relatedReq.Page != 1 || client.relatedReq.Language != "en-US" {
			t.Fatalf("related req = %+v", client.relatedReq)
		}
		var decoded tmdb.TitlePage
		if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
			t.Fatalf("yaml.Unmarshal() error = %v", err)
		}
		if len(decoded.Results) != 1 {
			t.Fatalf("decoded output = %+v", decoded)
		}
	})

	t.Run("tmdb_discover_titles", func(t *testing.T) {
		client := &fakeTMDBClient{discoverResp: &tmdb.TitlePage{Page: 1, TotalPages: 2, TotalResults: 20, Results: makeTMDBSearchResults("discover", 2)}}
		reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{TMDBClient: client})
		if err != nil {
			t.Fatalf("NewReadOnlyRegistry() error = %v", err)
		}
		tool, _ := reg.Get("tmdb_discover_titles")
		got, err := tool.Execute(context.Background(), json.RawMessage(`{"media_type":"tv","page":3,"limit":1,"sort_by":"vote_average.desc","year":2024,"with_genres":[18,18,35],"with_people":[2,1],"with_keywords":[9]}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if client.discoverReq.MediaType != tmdb.MediaTypeTV || client.discoverReq.Page != 3 || client.discoverReq.Language != "en-US" || client.discoverReq.Region != "US" || client.discoverReq.SortBy != "vote_average.desc" || !client.discoverReq.IncludeAdult || client.discoverReq.Year == nil || *client.discoverReq.Year != 2024 {
			t.Fatalf("discover req = %+v", client.discoverReq)
		}
		if got, want := client.discoverReq.WithGenres, []int{18, 35}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Fatalf("discover genres = %#v", got)
		}
		if got, want := client.discoverReq.WithPeople, []int{1, 2}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Fatalf("discover people = %#v", got)
		}
		if got, want := client.discoverReq.WithKeywords, []int{9}; len(got) != len(want) || got[0] != want[0] {
			t.Fatalf("discover keywords = %#v", got)
		}
		var decoded tmdb.TitlePage
		if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
			t.Fatalf("yaml.Unmarshal() error = %v", err)
		}
		if len(decoded.Results) != 1 {
			t.Fatalf("decoded output = %+v", decoded)
		}
	})

	t.Run("tmdb_get_reference_data", func(t *testing.T) {
		client := &fakeTMDBClient{referenceResp: makeTMDBReferenceData()}
		reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{TMDBClient: client})
		if err != nil {
			t.Fatalf("NewReadOnlyRegistry() error = %v", err)
		}
		tool, _ := reg.Get("tmdb_get_reference_data")
		got, err := tool.Execute(context.Background(), json.RawMessage(`{"kind":"genres","media_type":"movie","limit":1}`))
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if client.referenceReq.Kind != "genres" || client.referenceReq.MediaType != tmdb.MediaTypeMovie || client.referenceReq.Language != "en-US" {
			t.Fatalf("reference req = %+v", client.referenceReq)
		}
		var decoded tmdb.ReferenceData
		if err := yaml.Unmarshal([]byte(got), &decoded); err != nil {
			t.Fatalf("yaml.Unmarshal() error = %v", err)
		}
		if len(decoded.Genres) != 1 || len(decoded.ChangeKeys) != 1 {
			t.Fatalf("decoded output = %+v", decoded)
		}
	})
}

func TestTMDBReadOnlyToolsValidation(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{TMDBClient: &fakeTMDBClient{}})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}

	if _, ok := reg.Get("tmdb_search"); !ok {
		t.Fatal("tool missing")
	}
	if tool, _ := reg.Get("tmdb_search"); tool.Execute == nil {
		t.Fatal("tool missing execute")
	}

	tool, _ := reg.Get("tmdb_search")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"query":"x","media_type":"bad"}`)); err == nil {
		t.Fatal("Execute() error = nil, want validation error")
	}

	tool, _ = reg.Get("tmdb_get_related_titles")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"media_type":"movie","id":1,"relation":"bad"}`)); err == nil {
		t.Fatal("Execute() error = nil, want validation error")
	}

	tool, _ = reg.Get("tmdb_get_reference_data")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"kind":"bad"}`)); err == nil {
		t.Fatal("Execute() error = nil, want validation error")
	}

	tool, _ = reg.Get("tmdb_find_external_id")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"external_id":"x","external_source":"freebase_id"}`)); err == nil {
		t.Fatal("Execute() error = nil, want legacy external source validation error")
	}

	tool, _ = reg.Get("tmdb_discover_titles")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"media_type":"movie","with_genres":[0]}`)); err == nil {
		t.Fatal("Execute() error = nil, want invalid int list validation error")
	}
}

func TestTMDBReadOnlyToolsMissingDependency(t *testing.T) {
	reg, err := NewReadOnlyRegistry(ReadOnlyToolDeps{})
	if err != nil {
		t.Fatalf("NewReadOnlyRegistry() error = %v", err)
	}
	tool, _ := reg.Get("tmdb_search")
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"query":"x","media_type":"movie"}`)); err == nil {
		t.Fatal("Execute() error = nil, want dependency error")
	}
}
