package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/discover"
	"github.com/vasujain275/milo/internal/entities"
	"github.com/vasujain275/milo/internal/profile"
	"github.com/vasujain275/milo/internal/recommendation"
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
