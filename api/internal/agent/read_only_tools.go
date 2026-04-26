package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/discover"
	"github.com/vasujain275/milo/internal/entities"
	"github.com/vasujain275/milo/internal/recommendation"
)

type DiscoverFeedProvider interface {
	GetFeed(context.Context) (*discover.FeedResponse, error)
}

type RecommendationFeedBuilder interface {
	BuildFeed(ctx context.Context, userID uuid.UUID) ([]recommendation.Section, error)
}

type TitleSearcher interface {
	SearchTitles(context.Context, string, *string, int32) ([]entities.UnifiedTitle, error)
}

type TitleDetailer interface {
	GetTitleDetailByID(context.Context, uuid.UUID) (*entities.TitleDetail, error)
}

type ReadOnlyToolDeps struct {
	FeedProvider              DiscoverFeedProvider
	RecommendationFeedBuilder RecommendationFeedBuilder
	TitleSearcher             TitleSearcher
	TitleDetailer             TitleDetailer
}

type searchTitlesInput struct {
	Query     string  `json:"query"`
	TitleType *string `json:"title_type,omitempty"`
	Limit     *int32  `json:"limit,omitempty"`
}

type searchTitlesOutput struct {
	Items []entities.UnifiedTitle `json:"items"`
}

type recommendationFeedInput struct {
	LimitPerSection *int `json:"limit_per_section,omitempty"`
}

type recommendationFeedOutput struct {
	Sections []recommendationFeedSection `json:"sections"`
}

type recommendationFeedSection struct {
	SectionID string                   `json:"section_id"`
	Title     string                   `json:"title"`
	Narration string                   `json:"narration"`
	Cards     []recommendationFeedCard `json:"cards"`
}

type recommendationFeedCard struct {
	UnifiedTitleID   string   `json:"unified_title_id"`
	TitleType        string   `json:"title_type"`
	CanonicalName    string   `json:"canonical_name"`
	PosterURL        string   `json:"poster_url"`
	Year             int      `json:"year"`
	ShortRationale   string   `json:"short_rationale"`
	MatchedSignals   []string `json:"matched_signals"`
	AvailableActions []string `json:"available_actions"`
}

type recommendationExplanationInput struct {
	UnifiedTitleID string `json:"unified_title_id"`
}

type recommendationExplanationOutput struct {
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

func NewReadOnlyRegistry(deps ReadOnlyToolDeps) (*Registry, error) {
	registry := NewRegistry()
	for _, tool := range readOnlyTools(deps) {
		if err := registry.Register(tool); err != nil {
			return nil, err
		}
	}
	return registry, nil
}

func readOnlyTools(deps ReadOnlyToolDeps) []Tool {
	return []Tool{
		{
			Name:        "get_discover_feed",
			Description: "Get the current discover feed.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req struct{}
				if len(input) > 0 {
					if err := json.Unmarshal(input, &req); err != nil {
						return "", fmt.Errorf("invalid input: %w", err)
					}
				}
				if deps.FeedProvider == nil {
					return "", fmt.Errorf("discover feed provider is not configured")
				}
				feed, err := deps.FeedProvider.GetFeed(ctx)
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(feed)
			},
		},
		{
			Name:        "get_recommendation_feed",
			Description: "Get the current recommendation feed.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"limit_per_section":{"type":"integer","minimum":1,"maximum":5}},"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req recommendationFeedInput
				if len(input) > 0 {
					if err := json.Unmarshal(input, &req); err != nil {
						return "", fmt.Errorf("invalid input: %w", err)
					}
				}
				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.RecommendationFeedBuilder == nil {
					return "", fmt.Errorf("recommendation feed builder is not configured")
				}
				sections, err := deps.RecommendationFeedBuilder.BuildFeed(ctx, userID)
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(recommendationFeedOutput{Sections: trimRecommendationSections(sections, clampRecommendationFeedLimit(req.LimitPerSection))})
			},
		},
		{
			Name:        "explain_recommendation",
			Description: "Explain why a title is recommended.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"unified_title_id":{"type":"string"}},"required":["unified_title_id"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req recommendationExplanationInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				id := strings.TrimSpace(req.UnifiedTitleID)
				if id == "" {
					return "", fmt.Errorf("unified_title_id is required")
				}
				uuidValue, err := uuid.Parse(id)
				if err != nil {
					return "", fmt.Errorf("invalid unified_title_id: %w", err)
				}

				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.RecommendationFeedBuilder == nil {
					return "", fmt.Errorf("recommendation feed builder is not configured")
				}

				sections, err := deps.RecommendationFeedBuilder.BuildFeed(ctx, userID)
				if err != nil {
					return "", err
				}

				for _, section := range sections {
					for _, card := range section.Cards {
						if card.UnifiedTitleID != uuidValue.String() {
							continue
						}
						return marshalToolResultYAML(recommendationExplanationOutput{
							UnifiedTitleID:   card.UnifiedTitleID,
							CanonicalName:    card.CanonicalName,
							TitleType:        card.TitleType,
							Year:             card.Year,
							SectionID:        section.SectionID,
							SectionTitle:     section.Title,
							SectionNarration: section.Narration,
							ShortRationale:   card.ShortRationale,
							MatchedSignals:   append([]string(nil), card.MatchedSignals...),
							AvailableActions: append([]string(nil), card.AvailableActions...),
						})
					}
				}

				return "", fmt.Errorf("recommendation not found for title: %s", uuidValue.String())
			},
		},
		{
			Name:        "search_titles",
			Description: "Search titles by query, type, and limit.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"},"title_type":{"type":"string","enum":["anime","movie","series"]},"limit":{"type":"integer","minimum":1,"maximum":20}},"required":["query"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req searchTitlesInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				query := strings.TrimSpace(req.Query)
				if query == "" {
					return "", fmt.Errorf("query is required")
				}

				var titleType *string
				if req.TitleType != nil {
					normalized := strings.TrimSpace(*req.TitleType)
					if normalized != "" {
						if !entities.ValidTitleType(normalized) {
							return "", fmt.Errorf("invalid title_type: %s", normalized)
						}
						titleType = &normalized
					}
				}

				limit := clampSearchLimit(req.Limit)
				if deps.TitleSearcher == nil {
					return "", fmt.Errorf("title search service is not configured")
				}
				titles, err := deps.TitleSearcher.SearchTitles(ctx, query, titleType, limit)
				if err != nil {
					return "", err
				}

				return marshalToolResultYAML(searchTitlesOutput{Items: titles})
			},
		},
		{
			Name:        "get_title_details",
			Description: "Get a title's details by unified title ID.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"unified_title_id":{"type":"string"}},"required":["unified_title_id"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req struct {
					UnifiedTitleID string `json:"unified_title_id"`
				}
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				id := strings.TrimSpace(req.UnifiedTitleID)
				if id == "" {
					return "", fmt.Errorf("unified_title_id is required")
				}
				uuidValue, err := uuid.Parse(id)
				if err != nil {
					return "", fmt.Errorf("invalid unified_title_id: %w", err)
				}
				if deps.TitleDetailer == nil {
					return "", fmt.Errorf("title detail service is not configured")
				}
				detail, err := deps.TitleDetailer.GetTitleDetailByID(ctx, uuidValue)
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(detail)
			},
		},
	}
}

func clampRecommendationFeedLimit(limit *int) int {
	const (
		defaultRecommendationLimit = 3
		maxRecommendationLimit     = 5
	)

	if limit == nil || *limit <= 0 {
		return defaultRecommendationLimit
	}
	if *limit > maxRecommendationLimit {
		return maxRecommendationLimit
	}
	return *limit
}

func trimRecommendationSections(sections []recommendation.Section, limit int) []recommendationFeedSection {
	trimmed := make([]recommendationFeedSection, 0, len(sections))
	for _, section := range sections {
		cards := section.Cards
		if len(cards) > limit {
			cards = cards[:limit]
		}
		outputCards := make([]recommendationFeedCard, 0, len(cards))
		for _, card := range cards {
			matchedSignals := append([]string{}, card.MatchedSignals...)
			availableActions := append([]string{}, card.AvailableActions...)
			outputCards = append(outputCards, recommendationFeedCard{
				UnifiedTitleID:   card.UnifiedTitleID,
				TitleType:        card.TitleType,
				CanonicalName:    card.CanonicalName,
				PosterURL:        card.PosterURL,
				Year:             card.Year,
				ShortRationale:   card.ShortRationale,
				MatchedSignals:   matchedSignals,
				AvailableActions: availableActions,
			})
		}
		trimmed = append(trimmed, recommendationFeedSection{
			SectionID: section.SectionID,
			Title:     section.Title,
			Narration: section.Narration,
			Cards:     outputCards,
		})
	}
	return trimmed
}

func clampSearchLimit(limit *int32) int32 {
	const (
		defaultSearchLimit int32 = 5
		maxSearchLimit     int32 = 20
	)

	if limit == nil || *limit <= 0 {
		return defaultSearchLimit
	}
	if *limit > maxSearchLimit {
		return maxSearchLimit
	}
	return *limit
}
