package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/discover"
	"github.com/vasujain275/milo/internal/entities"
)

type DiscoverFeedProvider interface {
	GetFeed(context.Context) (*discover.FeedResponse, error)
}

type TitleSearcher interface {
	SearchTitles(context.Context, string, *string, int32) ([]entities.UnifiedTitle, error)
}

type TitleDetailer interface {
	GetTitleDetailByID(context.Context, uuid.UUID) (*entities.TitleDetail, error)
}

type ReadOnlyToolDeps struct {
	FeedProvider  DiscoverFeedProvider
	TitleSearcher TitleSearcher
	TitleDetailer TitleDetailer
}

type searchTitlesInput struct {
	Query     string  `json:"query"`
	TitleType *string `json:"title_type,omitempty"`
	Limit     *int32  `json:"limit,omitempty"`
}

type searchTitlesOutput struct {
	Items []entities.UnifiedTitle `json:"items"`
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
				payload, err := json.Marshal(feed)
				if err != nil {
					return "", fmt.Errorf("marshal discover feed: %w", err)
				}
				return string(payload), nil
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

				payload, err := json.Marshal(searchTitlesOutput{Items: titles})
				if err != nil {
					return "", fmt.Errorf("marshal search titles: %w", err)
				}
				return string(payload), nil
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
				payload, err := json.Marshal(detail)
				if err != nil {
					return "", fmt.Errorf("marshal title details: %w", err)
				}
				return string(payload), nil
			},
		},
	}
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
