package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/discover"
	"github.com/vasujain275/milo/internal/entities"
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
	if err := json.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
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
		Items []entities.UnifiedTitle `json:"items"`
	}
	if err := json.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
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
	if err := json.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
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
