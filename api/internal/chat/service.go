package chat

import (
	"context"
	"fmt"
	"strings"

	pf "github.com/The-Pocket/PocketFlow-Go"
	"github.com/vasujain275/milo/internal/discover"
	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/provider/openai"
)

type FeedProvider interface {
	GetFeed(ctx context.Context) (*discover.FeedResponse, error)
}

type Service struct {
	model        string
	apiKey       string
	feedProvider FeedProvider
}

func NewService(model, apiKey string, feedProvider ...FeedProvider) *Service {
	if model == "" {
		model = "gpt-5-mini"
	}
	var provider FeedProvider
	if len(feedProvider) > 0 {
		provider = feedProvider[0]
	}
	return &Service{model: model, apiKey: apiKey, feedProvider: provider}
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

	return s.streamLLM(ctx, message, emit)
}

func (s *Service) streamLLM(ctx context.Context, message string, emit func(StreamEvent) error) error {
	if strings.TrimSpace(s.apiKey) == "" {
		return fmt.Errorf("chat provider not configured: OPENAI_API_KEY is missing")
	}

	start := pf.NewNode().
		SetPrep(func(_ *pf.PfContext, params map[string]any) (any, error) {
			message, _ := params["message"].(string)
			message = strings.TrimSpace(message)
			if message == "" {
				return nil, fmt.Errorf("message is required")
			}
			params["message"] = message
			return nil, nil
		}).
		SetExec(func(_ *pf.PfContext, params map[string]any, _ any) (any, error) {
			message, _ := params["message"].(string)
			stream, err := goai.StreamText(ctx, openai.Chat(s.model, openai.WithAPIKey(s.apiKey)),
				goai.WithSystem("You are Milo, a concise movie and anime recommendation assistant. Answer directly and keep it short."),
				goai.WithPrompt(message),
			)
			if err != nil {
				return nil, err
			}
			for text := range stream.TextStream() {
				if text == "" {
					continue
				}
				if err := emit(StreamEvent{Type: "delta", Text: text}); err != nil {
					return nil, err
				}
			}
			if err := stream.Err(); err != nil {
				return nil, err
			}
			return nil, nil
		}).
		SetPost(func(_ *pf.PfContext, _ map[string]any, _ any, _ any) (string, error) {
			if err := emit(StreamEvent{Type: "done"}); err != nil {
				return "", err
			}
			return pf.DefaultAction, nil
		})

	flowRunner := pf.NewFlow(start)
	flowRunner.SetParams(map[string]any{"message": message})
	_, err := flowRunner.Run(pf.WithParam(ctx, nil))
	return err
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
			Type:             "recommendation_card",
			UnifiedTitleID:   card.UnifiedTitleID,
			TitleType:        card.TitleType,
			Title:            card.CanonicalName,
			Metadata:         recommendationCardMetadata(card),
			Rationale:        recommendationCardRationale(card),
			PosterURL:        card.PosterURL,
			Year:             card.Year,
			MatchedSignals:   card.MatchedSignals,
			AvailableActions: card.AvailableActions,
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

func recommendationCardMetadata(card discover.Card) string {
	parts := make([]string, 0, 2)
	if titleType := readableTitleType(card.TitleType); titleType != "" {
		parts = append(parts, titleType)
	}
	if card.Year > 0 {
		parts = append(parts, fmt.Sprintf("%d", card.Year))
	}
	return strings.Join(parts, " • ")
}

func recommendationCardRationale(card discover.Card) string {
	if rationale := strings.TrimSpace(card.ShortRationale); rationale != "" {
		return rationale
	}
	return "Pulled from your shared discover feed."
}

func readableTitleType(titleType string) string {
	switch strings.ToLower(strings.TrimSpace(titleType)) {
	case "anime":
		return "Anime"
	case "movie":
		return "Movie"
	case "series", "tv", "show":
		return "Series"
	default:
		return strings.TrimSpace(titleType)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
