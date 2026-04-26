package chat

import (
	"context"
	"errors"
	"testing"

	"github.com/vasujain275/milo/internal/discover"
)

type stubFeedProvider struct {
	feed *discover.FeedResponse
	err  error
}

func (s stubFeedProvider) GetFeed(context.Context) (*discover.FeedResponse, error) {
	return s.feed, s.err
}

func TestIsRecommendationRequest(t *testing.T) {
	tests := []struct {
		name    string
		message string
		want    bool
	}{
		{name: "recommend", message: "Recommend something good", want: true},
		{name: "watch next", message: "What should I watch next?", want: true},
		{name: "plain chat", message: "Tell me about this title", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isRecommendationRequest(tt.message); got != tt.want {
				t.Fatalf("isRecommendationRequest() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStreamRecommendationFeedEmitsCards(t *testing.T) {
	svc := &Service{feedProvider: stubFeedProvider{feed: &discover.FeedResponse{
		FeedID: "feed-123",
		Sections: []discover.Section{
			{Title: "Empty", Cards: nil},
			{
				SectionID: "section-1",
				Title:     "Top Picks",
				Narration: "A few strong matches from the shared feed.",
				Cards: []discover.Card{
					{UnifiedTitleID: "1", TitleType: "movie", CanonicalName: "First", PosterURL: "https://example.com/first.jpg", Year: 2024, ShortRationale: "Fast-paced and stylish.", MatchedSignals: []string{"pace", "style"}, AvailableActions: []string{discover.ActionAddToWatchlist, discover.ActionMoreLikeThis}},
					{UnifiedTitleID: "2", TitleType: "series", CanonicalName: "Second", Year: 2023, ShortRationale: "A great character arc."},
					{UnifiedTitleID: "3", TitleType: "anime", CanonicalName: "Third", Year: 2022, ShortRationale: "A sharp pick for this week."},
					{UnifiedTitleID: "4", TitleType: "movie", CanonicalName: "Fourth"},
				},
			},
		},
	}}}

	var events []StreamEvent
	ok, err := svc.streamRecommendationFeed(context.Background(), func(event StreamEvent) error {
		events = append(events, event)
		return nil
	})
	if err != nil {
		t.Fatalf("streamRecommendationFeed() error = %v", err)
	}
	if !ok {
		t.Fatalf("streamRecommendationFeed() = false, want true")
	}
	if got := len(events); got != 5 {
		t.Fatalf("len(events) = %d, want 5", got)
	}
	if events[0].Type != "delta" {
		t.Fatalf("events[0].Type = %q, want delta", events[0].Type)
	}
	if events[1].Type != "recommendation_card" || events[1].Card == nil {
		t.Fatalf("events[1] = %+v, want first recommendation card with nested payload", events[1])
	}
	if card := events[1].Card; card.UnifiedTitleID != "1" || card.TitleType != "movie" || card.CanonicalName != "First" {
		t.Fatalf("events[1].Card = %+v, want canonical card copied", card)
	}
	if card := events[1].Card; card.PosterURL != "https://example.com/first.jpg" || card.Year != 2024 || card.ShortRationale != "Fast-paced and stylish." {
		t.Fatalf("events[1].Card media = %+v, want poster/year/rationale copied", card)
	}
	if got, want := events[1].Card.MatchedSignals, []string{"pace", "style"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("events[1].Card.MatchedSignals = %#v, want %#v", got, want)
	}
	if got, want := events[1].Card.AvailableActions, []string{discover.ActionAddToWatchlist, discover.ActionMoreLikeThis}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("events[1].Card.AvailableActions = %#v, want %#v", got, want)
	}
	if events[1].FeedID != "feed-123" || events[1].SectionID != "section-1" || events[1].SectionNarration != "A few strong matches from the shared feed." {
		t.Fatalf("events[1] feed/section payload = %+v, want feed/section copied", events[1])
	}
	if events[4].Type != "done" {
		t.Fatalf("events[4].Type = %q, want done", events[4].Type)
	}
}

func TestStreamRecommendationFeedFallsBackWhenFeedMissing(t *testing.T) {
	svc := &Service{feedProvider: stubFeedProvider{err: errors.New("boom")}}
	var events []StreamEvent
	ok, err := svc.streamRecommendationFeed(context.Background(), func(event StreamEvent) error {
		events = append(events, event)
		return nil
	})
	if err != nil {
		t.Fatalf("streamRecommendationFeed() error = %v", err)
	}
	if ok {
		t.Fatalf("streamRecommendationFeed() = true, want false")
	}
	if len(events) != 0 {
		t.Fatalf("expected no events, got %d", len(events))
	}
}
