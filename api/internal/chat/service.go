package chat

import (
	"context"
	"fmt"
	"strings"

	"github.com/vasujain275/milo/internal/agent"
	"github.com/vasujain275/milo/internal/discover"
)

type FeedProvider interface {
	GetFeed(ctx context.Context) (*discover.FeedResponse, error)
}

type runtimeStreamer interface {
	Stream(ctx context.Context, req agent.Request, emit func(agent.Event) error) error
}

type Service struct {
	feedProvider FeedProvider
	runtime      runtimeStreamer
}

var runtimeFactory = func(model, apiKey string) runtimeStreamer {
	return agent.NewRuntime(model, apiKey)
}

func NewService(model, apiKey string, feedProvider ...FeedProvider) *Service {
	return newService(model, apiKey, nil, feedProvider...)
}

func NewServiceWithRegistry(model, apiKey string, registry *agent.Registry, feedProvider ...FeedProvider) *Service {
	return newService(model, apiKey, registry, feedProvider...)
}

func newService(model, apiKey string, registry *agent.Registry, feedProvider ...FeedProvider) *Service {
	if model == "" {
		model = "gpt-5-mini"
	}
	var provider FeedProvider
	if len(feedProvider) > 0 {
		provider = feedProvider[0]
	}

	svc := &Service{feedProvider: provider}
	if strings.TrimSpace(apiKey) != "" {
		svc.runtime = runtimeFactory(model, apiKey)
		if registry != nil {
			if setter, ok := svc.runtime.(interface{ SetRegistry(*agent.Registry) }); ok {
				setter.SetRegistry(registry)
			}
		}
	}
	return svc
}

func (s *Service) Stream(ctx context.Context, req StreamRequest, emit func(StreamEvent) error) error {
	message := strings.TrimSpace(req.Message)
	if message == "" {
		return fmt.Errorf("message is required")
	}

	if isRecommendationRequest(message) && s.feedProvider != nil {
		if ok, err := s.streamRecommendationFeed(ctx, emit); err != nil {
			return err
		} else if ok {
			return nil
		}
	}

	if s.runtime == nil {
		return fmt.Errorf("chat provider not configured: OPENAI_API_KEY is missing")
	}

	return s.runtime.Stream(ctx, agent.Request{Message: message}, func(event agent.Event) error {
		return emit(StreamEvent{
			Type:       event.Type,
			Text:       event.Text,
			Message:    event.Message,
			ToolCall:   event.ToolCall,
			ToolResult: event.ToolResult,
		})
	})
}

func (s *Service) streamRecommendationFeed(ctx context.Context, emit func(StreamEvent) error) (bool, error) {
	feed, err := s.feedProvider.GetFeed(ctx)
	if err != nil || feed == nil {
		return false, nil
	}

	section, cards := firstRecommendationCards(feed)
	if section == nil || len(cards) == 0 {
		return false, nil
	}

	intro := recommendationIntro(section)
	if intro != "" {
		if err := emit(StreamEvent{Type: "delta", Text: intro}); err != nil {
			return false, err
		}
	}

	for _, card := range cards {
		if err := emit(StreamEvent{
			Type: "recommendation_card",
			Card: &RecommendationCard{
				UnifiedTitleID:   card.UnifiedTitleID,
				TitleType:        card.TitleType,
				CanonicalName:    card.CanonicalName,
				PosterURL:        card.PosterURL,
				Year:             card.Year,
				ShortRationale:   recommendationCardRationale(card),
				MatchedSignals:   card.MatchedSignals,
				AvailableActions: card.AvailableActions,
			},
			FeedID:           feed.FeedID,
			SectionID:        section.SectionID,
			SectionNarration: section.Narration,
		}); err != nil {
			return false, err
		}
	}

	if err := emit(StreamEvent{Type: "done"}); err != nil {
		return false, err
	}
	return true, nil
}

func isRecommendationRequest(message string) bool {
	lower := strings.ToLower(message)
	phrases := []string{
		"recommend",
		"suggestion",
		"suggest",
		"what should i watch",
		"watch next",
		"pick for me",
		"anime",
		"movie",
		"show",
		"series",
	}
	for _, phrase := range phrases {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

func firstRecommendationCards(feed *discover.FeedResponse) (*discover.Section, []discover.Card) {
	for i := range feed.Sections {
		section := &feed.Sections[i]
		cards := make([]discover.Card, 0, minInt(3, len(section.Cards)))
		for _, card := range section.Cards {
			if strings.TrimSpace(card.CanonicalName) == "" {
				continue
			}
			cards = append(cards, card)
			if len(cards) == 3 {
				break
			}
		}
		if len(cards) > 0 {
			return section, cards
		}
	}
	return nil, nil
}

func recommendationIntro(section *discover.Section) string {
	parts := make([]string, 0, 2)
	if title := strings.TrimSpace(section.Title); title != "" {
		parts = append(parts, title)
	}
	if narration := strings.TrimSpace(section.Narration); narration != "" {
		parts = append(parts, narration)
	}
	if len(parts) == 0 {
		return "Here are a few picks from your feed."
	}
	return strings.Join(parts, "\n\n")
}

func recommendationCardRationale(card discover.Card) string {
	if rationale := strings.TrimSpace(card.ShortRationale); rationale != "" {
		return rationale
	}
	return "Pulled from your shared discover feed."
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
