package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/anilist"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/discover"
	"github.com/vasujain275/milo/internal/entities"
	"github.com/vasujain275/milo/internal/profile"
	"github.com/vasujain275/milo/internal/recommendation"
	"github.com/vasujain275/milo/internal/tmdb"
	"github.com/vasujain275/milo/internal/watchhistory"
	"github.com/vasujain275/milo/internal/watchlist"
	"github.com/vasujain275/milo/internal/websearch"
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

type UserProfiler interface {
	GetProfile(context.Context, uuid.UUID) (*profile.ProfileResponse, error)
}

type WatchHistoryReader interface {
	GetHistory(context.Context, uuid.UUID, watchhistory.HistoryFilters) ([]watchhistory.WatchEntry, error)
}

type WatchlistReader interface {
	GetWatchlist(context.Context, uuid.UUID) ([]watchlist.Entry, error)
}

type ReadOnlyToolDeps struct {
	FeedProvider              DiscoverFeedProvider
	RecommendationFeedBuilder RecommendationFeedBuilder
	TitleSearcher             TitleSearcher
	TitleDetailer             TitleDetailer
	UserProfiler              UserProfiler
	WatchHistoryReader        WatchHistoryReader
	WatchlistReader           WatchlistReader
	MemoryService             MemoryToolService
	TMDBClient                tmdb.TMDBClient
	AniListClient             anilist.AniListClient
	WebSearchClient           websearch.Client
}

type searchTitlesInput struct {
	Query     string  `json:"query"`
	TitleType *string `json:"title_type,omitempty"`
	Limit     *int32  `json:"limit,omitempty"`
}

type searchTitlesOutput struct {
	Items []entities.UnifiedTitle `json:"items"`
}

type webSearchInput struct {
	Query string `json:"query"`
	Limit *int   `json:"limit,omitempty"`
}

type webSearchOutput struct {
	Query   string             `json:"query" yaml:"query"`
	Results []websearch.Result `json:"results" yaml:"results"`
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

type watchHistoryInput struct {
	Status *string `json:"status,omitempty"`
	Limit  *int    `json:"limit,omitempty"`
	Offset *int    `json:"offset,omitempty"`
}

type watchHistoryOutput struct {
	Items []watchhistory.WatchEntry `yaml:"items"`
}

type watchlistOutput struct {
	Items []watchlist.Entry `yaml:"items"`
}

const (
	tmdbDefaultLanguage = "en-US"
	tmdbDefaultRegion   = "US"
	tmdbDefaultLimit    = 10
	tmdbMaxLimit        = 20

	tmdbTitleCreditsLimit         = 15
	tmdbTitleVideosLimit          = 10
	tmdbTitleImagesLimit          = 10
	tmdbTitleRecommendationsLimit = 10
	tmdbPersonCreditsLimit        = 15
	tmdbPersonCreditsPageLimit    = 10
)

type tmdbSearchInput struct {
	Query        string `json:"query"`
	MediaType    string `json:"media_type"`
	Language     string `json:"language,omitempty"`
	IncludeAdult *bool  `json:"include_adult,omitempty"`
	Year         *int   `json:"year,omitempty"`
	Page         *int   `json:"page,omitempty"`
	Limit        *int   `json:"limit,omitempty"`
}

type tmdbTitleInput struct {
	MediaType string   `json:"media_type"`
	ID        *int     `json:"id"`
	Language  string   `json:"language,omitempty"`
	Region    string   `json:"region,omitempty"`
	Include   []string `json:"include,omitempty"`
}

type tmdbPersonInput struct {
	ID       *int     `json:"id"`
	Language string   `json:"language,omitempty"`
	Include  []string `json:"include,omitempty"`
}

type tmdbFindExternalIDInput struct {
	ExternalID     string `json:"external_id"`
	ExternalSource string `json:"external_source"`
	MediaType      string `json:"media_type,omitempty"`
	Language       string `json:"language,omitempty"`
	Limit          *int   `json:"limit,omitempty"`
}

type tmdbWatchProvidersInput struct {
	MediaType string `json:"media_type"`
	ID        *int   `json:"id"`
	Region    string `json:"region,omitempty"`
}

type tmdbRelatedTitlesInput struct {
	MediaType string `json:"media_type"`
	ID        *int   `json:"id"`
	Relation  string `json:"relation"`
	Language  string `json:"language,omitempty"`
	Page      *int   `json:"page,omitempty"`
	Limit     *int   `json:"limit,omitempty"`
}

type tmdbDiscoverTitlesInput struct {
	MediaType    string `json:"media_type"`
	Language     string `json:"language,omitempty"`
	Region       string `json:"region,omitempty"`
	SortBy       string `json:"sort_by,omitempty"`
	Year         *int   `json:"year,omitempty"`
	WithGenres   []int  `json:"with_genres,omitempty"`
	WithPeople   []int  `json:"with_people,omitempty"`
	WithKeywords []int  `json:"with_keywords,omitempty"`
	Page         *int   `json:"page,omitempty"`
	Limit        *int   `json:"limit,omitempty"`
	IncludeAdult *bool  `json:"include_adult,omitempty"`
}

type tmdbReferenceDataInput struct {
	Kind      string `json:"kind"`
	MediaType string `json:"media_type,omitempty"`
	Language  string `json:"language,omitempty"`
	Limit     *int   `json:"limit,omitempty"`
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

const titleCardToolHint = " Use this before mentioning concrete movie, series, or anime titles so Milo can emit structured title refs for app title cards."

func readOnlyTools(deps ReadOnlyToolDeps) []Tool {
	tools := []Tool{
		{
			Name:        "web_search",
			Description: "Search the public web for current or missing information. Use when Milo's local/catalog/provider tools do not have enough information, or when facts may be recent, external, or uncertain.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":10}},"required":["query"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req webSearchInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				query := strings.TrimSpace(req.Query)
				if query == "" {
					return "", fmt.Errorf("query is required")
				}
				if deps.WebSearchClient == nil {
					return "", fmt.Errorf("web search client is not configured")
				}
				results, err := deps.WebSearchClient.Search(ctx, websearch.SearchRequest{Query: query, Limit: clampWebSearchLimit(req.Limit)})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(webSearchOutput{Query: query, Results: results})
			},
		},
		{
			Name:        "get_discover_feed",
			Description: "Get the current discover feed." + titleCardToolHint,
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
			Description: "Get the current recommendation feed." + titleCardToolHint,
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
			Description: "Explain why a title is recommended." + titleCardToolHint,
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
			Description: "Search titles by query, type, and limit." + titleCardToolHint,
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
			Name:        "get_user_profile",
			Description: "Get the authenticated user's profile.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req struct{}
				if len(input) > 0 {
					if err := json.Unmarshal(input, &req); err != nil {
						return "", fmt.Errorf("invalid input: %w", err)
					}
				}

				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.UserProfiler == nil {
					return "", fmt.Errorf("user profile service is not configured")
				}

				resp, err := deps.UserProfiler.GetProfile(ctx, userID)
				if err != nil {
					return "", err
				}

				return marshalToolResultYAML(resp)
			},
		},
		{
			Name:        "get_watch_history",
			Description: "Get the authenticated user's watch history.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"status":{"type":"string","enum":["watching","completed","on_hold","dropped","plan_to_watch"]},"limit":{"type":"integer","minimum":1,"maximum":20},"offset":{"type":"integer","minimum":0}},"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req watchHistoryInput
				if len(input) > 0 {
					if err := json.Unmarshal(input, &req); err != nil {
						return "", fmt.Errorf("invalid input: %w", err)
					}
				}

				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.WatchHistoryReader == nil {
					return "", fmt.Errorf("watch history service is not configured")
				}

				filters := watchhistory.HistoryFilters{Limit: 10, Offset: 0}
				if req.Status != nil {
					status := strings.TrimSpace(*req.Status)
					if status == "" {
						return "", fmt.Errorf("status is invalid")
					}
					if !validWatchHistoryStatus(status) {
						return "", fmt.Errorf("invalid status: %s", status)
					}
					filters.Status = &status
				}
				if req.Limit != nil {
					filters.Limit = clampWatchHistoryLimit(*req.Limit)
				}
				if req.Offset != nil {
					filters.Offset = clampWatchHistoryOffset(*req.Offset)
				}

				items, err := deps.WatchHistoryReader.GetHistory(ctx, userID, filters)
				if err != nil {
					return "", err
				}

				return marshalToolResultYAML(watchHistoryOutput{Items: items})
			},
		},
		{
			Name:        "get_watchlist",
			Description: "Get the authenticated user's watchlist.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req struct{}
				if len(input) > 0 {
					if err := json.Unmarshal(input, &req); err != nil {
						return "", fmt.Errorf("invalid input: %w", err)
					}
				}

				userID, ok := auth.GetUserID(ctx)
				if !ok {
					return "", fmt.Errorf("authenticated user is required")
				}
				if deps.WatchlistReader == nil {
					return "", fmt.Errorf("watchlist service is not configured")
				}

				items, err := deps.WatchlistReader.GetWatchlist(ctx, userID)
				if err != nil {
					return "", err
				}

				return marshalToolResultYAML(watchlistOutput{Items: items})
			},
		},
		{
			Name:        "get_title_details",
			Description: "Get a title's details by unified title ID." + titleCardToolHint,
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
		{
			Name:        "tmdb_search",
			Description: "Search TMDB titles and people." + titleCardToolHint,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"},"media_type":{"type":"string","enum":["movie","tv","multi","person"]},"language":{"type":"string"},"include_adult":{"type":"boolean"},"year":{"type":"integer","minimum":1874},"page":{"type":"integer","minimum":1},"limit":{"type":"integer","minimum":1,"maximum":20}},"required":["query","media_type"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req tmdbSearchInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				query := strings.TrimSpace(req.Query)
				if query == "" {
					return "", fmt.Errorf("query is required")
				}

				mediaType, err := parseTMDBMediaType(req.MediaType, tmdb.MediaTypeMovie, tmdb.MediaTypeTV, tmdb.MediaTypeMulti, tmdb.MediaTypePerson)
				if err != nil {
					return "", err
				}
				if deps.TMDBClient == nil {
					return "", fmt.Errorf("tmdb client is not configured")
				}

				resp, err := deps.TMDBClient.Search(ctx, tmdb.SearchRequest{
					Query:        query,
					MediaType:    mediaType,
					Page:         clampTMDBPage(req.Page),
					Language:     normalizeTMDBLanguage(req.Language),
					IncludeAdult: normalizeTMDBBool(req.IncludeAdult, true),
					Year:         req.Year,
				})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimSearchResponse(resp, clampTMDBResultLimit(req.Limit)))
			},
		},
		{
			Name:        "tmdb_get_title",
			Description: "Get TMDB title metadata." + titleCardToolHint,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"media_type":{"type":"string","enum":["movie","tv"]},"id":{"type":"integer","minimum":1},"language":{"type":"string"},"region":{"type":"string"},"include":{"type":"array","items":{"type":"string","enum":["credits","videos","images","external_ids","recommendations","similar","watch/providers"]}}},"required":["media_type","id"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req tmdbTitleInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				mediaType, err := parseTMDBMediaType(req.MediaType, tmdb.MediaTypeMovie, tmdb.MediaTypeTV)
				if err != nil {
					return "", err
				}
				if req.ID == nil || *req.ID < 1 {
					return "", fmt.Errorf("id is required")
				}
				includes, err := validateTMDBIncludes(req.Include, map[string]struct{}{
					"credits": {}, "videos": {}, "images": {}, "external_ids": {}, "recommendations": {}, "similar": {}, "watch/providers": {},
				})
				if err != nil {
					return "", err
				}
				if deps.TMDBClient == nil {
					return "", fmt.Errorf("tmdb client is not configured")
				}

				detail, err := deps.TMDBClient.GetTitle(ctx, tmdb.TitleRequest{
					MediaType: mediaType,
					ID:        *req.ID,
					Language:  normalizeTMDBLanguage(req.Language),
					Region:    normalizeTMDBRegion(req.Region),
					Include:   includes,
				})
				if err != nil {
					return "", err
				}
				trimmed := trimTitleDetails(detail)
				return marshalToolResultYAML(trimmed)
			},
		},
		{
			Name:        "tmdb_get_person",
			Description: "Get TMDB person metadata.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"id":{"type":"integer","minimum":1},"language":{"type":"string"},"include":{"type":"array","items":{"type":"string","enum":["combined_credits","movie_credits","tv_credits","external_ids","images"]}}},"required":["id"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req tmdbPersonInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				if req.ID == nil || *req.ID < 1 {
					return "", fmt.Errorf("id is required")
				}
				includes, err := validateTMDBIncludes(req.Include, map[string]struct{}{
					"combined_credits": {}, "movie_credits": {}, "tv_credits": {}, "external_ids": {}, "images": {},
				})
				if err != nil {
					return "", err
				}
				if deps.TMDBClient == nil {
					return "", fmt.Errorf("tmdb client is not configured")
				}

				detail, err := deps.TMDBClient.GetPerson(ctx, tmdb.PersonRequest{
					ID:       *req.ID,
					Language: normalizeTMDBLanguage(req.Language),
					Include:  includes,
				})
				if err != nil {
					return "", err
				}
				trimmed := trimPersonDetails(detail)
				return marshalToolResultYAML(trimmed)
			},
		},
		{
			Name:        "tmdb_find_external_id",
			Description: "Resolve a TMDB external identifier.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"external_id":{"type":"string"},"external_source":{"type":"string","enum":["imdb_id","facebook_id","instagram_id","tvdb_id","tiktok_id","twitter_id","wikidata_id","youtube_id"]},"media_type":{"type":"string","enum":["movie","tv","multi","person"]},"language":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":20}},"required":["external_id","external_source"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req tmdbFindExternalIDInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				externalID := strings.TrimSpace(req.ExternalID)
				if externalID == "" {
					return "", fmt.Errorf("external_id is required")
				}
				externalSource := strings.TrimSpace(req.ExternalSource)
				if externalSource == "" {
					return "", fmt.Errorf("external_source is required")
				}
				switch externalSource {
				case "imdb_id", "facebook_id", "instagram_id", "tvdb_id", "tiktok_id", "twitter_id", "wikidata_id", "youtube_id":
				default:
					return "", fmt.Errorf("invalid external_source: %s", externalSource)
				}
				mediaType, err := parseOptionalTMDBMediaType(req.MediaType, tmdb.MediaTypeMovie, tmdb.MediaTypeTV, tmdb.MediaTypeMulti, tmdb.MediaTypePerson)
				if err != nil {
					return "", err
				}
				if mediaType == "" {
					mediaType = tmdb.MediaTypeMulti
				}
				if deps.TMDBClient == nil {
					return "", fmt.Errorf("tmdb client is not configured")
				}

				resp, err := deps.TMDBClient.FindExternalID(ctx, tmdb.ExternalIDRequest{
					ExternalID:     externalID,
					ExternalSource: externalSource,
					MediaType:      mediaType,
					Language:       normalizeTMDBLanguage(req.Language),
				})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimFindResults(resp, mediaType, clampTMDBResultLimit(req.Limit)))
			},
		},
		{
			Name:        "tmdb_get_watch_providers",
			Description: "Get TMDB watch providers for a title.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"media_type":{"type":"string","enum":["movie","tv"]},"id":{"type":"integer","minimum":1},"region":{"type":"string"}},"required":["media_type","id"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req tmdbWatchProvidersInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				mediaType, err := parseTMDBMediaType(req.MediaType, tmdb.MediaTypeMovie, tmdb.MediaTypeTV)
				if err != nil {
					return "", err
				}
				if req.ID == nil || *req.ID < 1 {
					return "", fmt.Errorf("id is required")
				}
				if deps.TMDBClient == nil {
					return "", fmt.Errorf("tmdb client is not configured")
				}

				resp, err := deps.TMDBClient.GetWatchProviders(ctx, tmdb.WatchProviderRequest{MediaType: mediaType, ID: *req.ID, Region: normalizeTMDBRegion(req.Region)})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimWatchProviders(resp, normalizeTMDBRegion(req.Region), tmdbDefaultLimit))
			},
		},
		{
			Name:        "tmdb_get_related_titles",
			Description: "Get TMDB related titles." + titleCardToolHint,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"media_type":{"type":"string","enum":["movie","tv"]},"id":{"type":"integer","minimum":1},"relation":{"type":"string","enum":["recommendations","similar"]},"language":{"type":"string"},"page":{"type":"integer","minimum":1},"limit":{"type":"integer","minimum":1,"maximum":20}},"required":["media_type","id","relation"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req tmdbRelatedTitlesInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				mediaType, err := parseTMDBMediaType(req.MediaType, tmdb.MediaTypeMovie, tmdb.MediaTypeTV)
				if err != nil {
					return "", err
				}
				if req.ID == nil || *req.ID < 1 {
					return "", fmt.Errorf("id is required")
				}
				relation := strings.TrimSpace(req.Relation)
				switch relation {
				case "recommendations", "similar":
				default:
					return "", fmt.Errorf("invalid relation: %s", relation)
				}
				if deps.TMDBClient == nil {
					return "", fmt.Errorf("tmdb client is not configured")
				}

				resp, err := deps.TMDBClient.GetRelatedTitles(ctx, tmdb.RelatedRequest{MediaType: mediaType, ID: *req.ID, Relation: relation, Language: normalizeTMDBLanguage(req.Language), Page: clampTMDBPage(req.Page)})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimTitlePage(resp, clampTMDBResultLimit(req.Limit)))
			},
		},
		{
			Name:        "tmdb_discover_titles",
			Description: "Discover TMDB titles." + titleCardToolHint,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"media_type":{"type":"string","enum":["movie","tv"]},"language":{"type":"string"},"region":{"type":"string"},"sort_by":{"type":"string"},"year":{"type":"integer","minimum":1874},"with_genres":{"type":"array","maxItems":20,"items":{"type":"integer","minimum":1}},"with_people":{"type":"array","maxItems":20,"items":{"type":"integer","minimum":1}},"with_keywords":{"type":"array","maxItems":20,"items":{"type":"integer","minimum":1}},"page":{"type":"integer","minimum":1},"limit":{"type":"integer","minimum":1,"maximum":20},"include_adult":{"type":"boolean"}},"required":["media_type"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req tmdbDiscoverTitlesInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				mediaType, err := parseTMDBMediaType(req.MediaType, tmdb.MediaTypeMovie, tmdb.MediaTypeTV)
				if err != nil {
					return "", err
				}
				if deps.TMDBClient == nil {
					return "", fmt.Errorf("tmdb client is not configured")
				}

				genres, err := normalizeTMDBIntList(req.WithGenres)
				if err != nil {
					return "", fmt.Errorf("with_genres: %w", err)
				}
				people, err := normalizeTMDBIntList(req.WithPeople)
				if err != nil {
					return "", fmt.Errorf("with_people: %w", err)
				}
				keywords, err := normalizeTMDBIntList(req.WithKeywords)
				if err != nil {
					return "", fmt.Errorf("with_keywords: %w", err)
				}

				resp, err := deps.TMDBClient.DiscoverTitles(ctx, tmdb.DiscoverRequest{MediaType: mediaType, Page: clampTMDBPage(req.Page), Language: normalizeTMDBLanguage(req.Language), Region: normalizeTMDBRegion(req.Region), SortBy: strings.TrimSpace(req.SortBy), Year: req.Year, WithGenres: genres, WithPeople: people, WithKeywords: keywords, IncludeAdult: normalizeTMDBBool(req.IncludeAdult, true)})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimTitlePage(resp, clampTMDBResultLimit(req.Limit)))
			},
		},
		{
			Name:        "tmdb_get_reference_data",
			Description: "Get TMDB reference data.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"kind":{"type":"string","enum":["genres","configuration"]},"media_type":{"type":"string","enum":["movie","tv"]},"language":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":20}},"required":["kind"],"additionalProperties":false}`),
			Execute: func(ctx context.Context, input json.RawMessage) (string, error) {
				var req tmdbReferenceDataInput
				if err := json.Unmarshal(input, &req); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}

				kind := strings.TrimSpace(req.Kind)
				if kind != "genres" && kind != "configuration" {
					return "", fmt.Errorf("invalid kind: %s", kind)
				}
				mediaType, err := validateReferenceKindMedia(kind, req.MediaType)
				if err != nil {
					return "", err
				}
				if deps.TMDBClient == nil {
					return "", fmt.Errorf("tmdb client is not configured")
				}

				resp, err := deps.TMDBClient.GetReferenceData(ctx, tmdb.ReferenceRequest{Kind: kind, MediaType: mediaType, Language: normalizeTMDBLanguage(req.Language)})
				if err != nil {
					return "", err
				}
				return marshalToolResultYAML(trimReferenceData(resp, clampTMDBResultLimit(req.Limit)))
			},
		},
	}
	tools = append(tools, memoryTools(deps)...)
	tools = append(tools, anilistTools(deps)...)
	return tools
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

func clampWebSearchLimit(limit *int) int {
	if limit == nil || *limit <= 0 {
		return 5
	}
	if *limit > 10 {
		return 10
	}
	return *limit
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

func validWatchHistoryStatus(status string) bool {
	switch status {
	case "watching", "completed", "on_hold", "dropped", "plan_to_watch":
		return true
	default:
		return false
	}
}

func clampWatchHistoryLimit(limit int) int32 {
	if limit <= 0 {
		return 10
	}
	if limit > 20 {
		return 20
	}
	return int32(limit)
}

func clampWatchHistoryOffset(offset int) int32 {
	if offset < 0 {
		return 0
	}
	return int32(offset)
}

func clampTMDBLimit(limit *int) int {
	if limit == nil || *limit <= 0 {
		return tmdbDefaultLimit
	}
	if *limit > tmdbMaxLimit {
		return tmdbMaxLimit
	}
	return *limit
}

func clampTMDBPage(page *int) int {
	if page == nil || *page < 1 {
		return 1
	}
	return *page
}

func normalizeTMDBLanguage(language string) string {
	language = strings.TrimSpace(language)
	if language == "" {
		return tmdbDefaultLanguage
	}
	return language
}

func normalizeTMDBRegion(region string) string {
	region = strings.TrimSpace(region)
	if region == "" {
		return tmdbDefaultRegion
	}
	return region
}

func normalizeTMDBBool(v *bool, defaultValue bool) bool {
	if v == nil {
		return defaultValue
	}
	return *v
}

func parseTMDBMediaType(value string, allowed ...tmdb.MediaType) (tmdb.MediaType, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("media_type is required")
	}
	mediaType := tmdb.MediaType(value)
	for _, allowedType := range allowed {
		if mediaType == allowedType {
			return mediaType, nil
		}
	}
	return "", fmt.Errorf("invalid media_type: %s", value)
}

func parseOptionalTMDBMediaType(value string, allowed ...tmdb.MediaType) (tmdb.MediaType, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	return parseTMDBMediaType(value, allowed...)
}

func validateTMDBIncludes(includes []string, allowed map[string]struct{}) ([]string, error) {
	if len(includes) == 0 {
		return nil, nil
	}
	cleaned := make([]string, 0, len(includes))
	seen := make(map[string]struct{}, len(includes))
	for _, include := range includes {
		include = strings.TrimSpace(include)
		if include == "" {
			continue
		}
		if _, ok := allowed[include]; !ok {
			return nil, fmt.Errorf("invalid include: %s", include)
		}
		if _, ok := seen[include]; ok {
			continue
		}
		seen[include] = struct{}{}
		cleaned = append(cleaned, include)
	}
	sort.Strings(cleaned)
	return cleaned, nil
}

func clampTMDBResultLimit(limit *int) int {
	return clampTMDBLimit(limit)
}

func trimSearchResponse(resp *tmdb.SearchResponse, limit int) tmdb.SearchResponse {
	if resp == nil {
		return tmdb.SearchResponse{}
	}
	out := *resp
	if limit > 0 && len(out.Results) > limit {
		out.Results = append([]tmdb.SearchResult(nil), out.Results[:limit]...)
	} else {
		out.Results = append([]tmdb.SearchResult(nil), out.Results...)
	}
	return out
}

func trimTitlePage(page *tmdb.TitlePage, limit int) tmdb.TitlePage {
	if page == nil {
		return tmdb.TitlePage{}
	}
	out := *page
	if limit > 0 && len(out.Results) > limit {
		out.Results = append([]tmdb.SearchResult(nil), out.Results[:limit]...)
	} else {
		out.Results = append([]tmdb.SearchResult(nil), out.Results...)
	}
	return out
}

func trimCreditCollection(credits *tmdb.CreditCollection, castLimit, crewLimit int) *tmdb.CreditCollection {
	if credits == nil {
		return nil
	}
	out := *credits
	out.Cast = trimTMDBCredits(out.Cast, castLimit)
	out.Crew = trimTMDBCredits(out.Crew, crewLimit)
	return &out
}

func trimTMDBCredits(items []tmdb.CreditPerson, limit int) []tmdb.CreditPerson {
	if limit > 0 && len(items) > limit {
		return append([]tmdb.CreditPerson(nil), items[:limit]...)
	}
	return append([]tmdb.CreditPerson(nil), items...)
}

func trimTMDBVideos(videos *tmdb.VideoCollection, limit int) *tmdb.VideoCollection {
	if videos == nil {
		return nil
	}
	out := *videos
	if limit > 0 && len(out.Results) > limit {
		out.Results = append([]tmdb.Video(nil), out.Results[:limit]...)
	} else {
		out.Results = append([]tmdb.Video(nil), out.Results...)
	}
	return &out
}

func trimTMDBImages(images *tmdb.ImageCollection, limit int) *tmdb.ImageCollection {
	if images == nil {
		return nil
	}
	out := *images
	out.Backdrops = trimTMDBImageSlice(out.Backdrops, limit)
	out.Logos = trimTMDBImageSlice(out.Logos, limit)
	out.Posters = trimTMDBImageSlice(out.Posters, limit)
	out.Profiles = trimTMDBImageSlice(out.Profiles, limit)
	out.Stills = trimTMDBImageSlice(out.Stills, limit)
	return &out
}

func trimTMDBImageSlice(items []tmdb.Image, limit int) []tmdb.Image {
	if limit > 0 && len(items) > limit {
		return append([]tmdb.Image(nil), items[:limit]...)
	}
	return append([]tmdb.Image(nil), items...)
}

func trimReferenceData(data *tmdb.ReferenceData, limit int) tmdb.ReferenceData {
	if data == nil {
		return tmdb.ReferenceData{}
	}
	out := *data
	if limit > 0 && len(out.Genres) > limit {
		out.Genres = append([]tmdb.Genre(nil), out.Genres[:limit]...)
	} else {
		out.Genres = append([]tmdb.Genre(nil), out.Genres...)
	}
	if limit > 0 && len(out.ChangeKeys) > limit {
		out.ChangeKeys = append([]string(nil), out.ChangeKeys[:limit]...)
	} else {
		out.ChangeKeys = append([]string(nil), out.ChangeKeys...)
	}
	if out.Images != nil {
		images := *out.Images
		if limit > 0 && len(images.BackdropSizes) > limit {
			images.BackdropSizes = append([]string(nil), images.BackdropSizes[:limit]...)
		} else {
			images.BackdropSizes = append([]string(nil), images.BackdropSizes...)
		}
		if limit > 0 && len(images.LogoSizes) > limit {
			images.LogoSizes = append([]string(nil), images.LogoSizes[:limit]...)
		} else {
			images.LogoSizes = append([]string(nil), images.LogoSizes...)
		}
		if limit > 0 && len(images.PosterSizes) > limit {
			images.PosterSizes = append([]string(nil), images.PosterSizes[:limit]...)
		} else {
			images.PosterSizes = append([]string(nil), images.PosterSizes...)
		}
		if limit > 0 && len(images.ProfileSizes) > limit {
			images.ProfileSizes = append([]string(nil), images.ProfileSizes[:limit]...)
		} else {
			images.ProfileSizes = append([]string(nil), images.ProfileSizes...)
		}
		if limit > 0 && len(images.StillSizes) > limit {
			images.StillSizes = append([]string(nil), images.StillSizes[:limit]...)
		} else {
			images.StillSizes = append([]string(nil), images.StillSizes...)
		}
		out.Images = &images
	}
	return out
}

func trimWatchProviders(results *tmdb.WatchProviderResults, region string, limit int) tmdb.WatchProviderResults {
	if results == nil {
		return tmdb.WatchProviderResults{}
	}
	out := tmdb.WatchProviderResults{ID: results.ID}
	if region == "" {
		out.Results = make(map[string]tmdb.WatchProviderCountry)
		return out
	}
	if country, ok := results.Results[region]; ok {
		trimmed := country
		trimmed.Flatrate = trimTMDBProviders(trimmed.Flatrate, limit)
		trimmed.Buy = trimTMDBProviders(trimmed.Buy, limit)
		trimmed.Rent = trimTMDBProviders(trimmed.Rent, limit)
		out.Results = map[string]tmdb.WatchProviderCountry{region: trimmed}
		return out
	}
	out.Results = map[string]tmdb.WatchProviderCountry{}
	return out
}

func trimTMDBProviders(items []tmdb.WatchProvider, limit int) []tmdb.WatchProvider {
	if limit > 0 && len(items) > limit {
		return append([]tmdb.WatchProvider(nil), items[:limit]...)
	}
	return append([]tmdb.WatchProvider(nil), items...)
}

func trimFindResults(results *tmdb.FindResults, mediaType tmdb.MediaType, limit int) tmdb.FindResults {
	if results == nil {
		return tmdb.FindResults{}
	}
	out := *results
	out.MovieResults = trimTMDBSearchResults(out.MovieResults, limit)
	out.TVResults = trimTMDBSearchResults(out.TVResults, limit)
	out.PersonResults = trimTMDBSearchResults(out.PersonResults, limit)
	switch mediaType {
	case tmdb.MediaTypeMovie:
		out.TVResults = nil
		out.PersonResults = nil
	case tmdb.MediaTypeTV:
		out.MovieResults = nil
		out.PersonResults = nil
	case tmdb.MediaTypePerson:
		out.MovieResults = nil
		out.TVResults = nil
	}
	return out
}

func trimTMDBSearchResults(items []tmdb.SearchResult, limit int) []tmdb.SearchResult {
	if limit > 0 && len(items) > limit {
		return append([]tmdb.SearchResult(nil), items[:limit]...)
	}
	return append([]tmdb.SearchResult(nil), items...)
}

func trimTitleDetails(details *tmdb.TitleDetails) tmdb.TitleDetails {
	if details == nil {
		return tmdb.TitleDetails{}
	}
	out := *details
	out.Credits = trimCreditCollection(out.Credits, tmdbTitleCreditsLimit, tmdbTitleCreditsLimit)
	out.Videos = trimTMDBVideos(out.Videos, tmdbTitleVideosLimit)
	out.Images = trimTMDBImages(out.Images, tmdbTitleImagesLimit)
	if out.Recommendations != nil {
		recs := trimTitlePage(out.Recommendations, tmdbTitleRecommendationsLimit)
		out.Recommendations = &recs
	}
	if out.Similar != nil {
		similar := trimTitlePage(out.Similar, tmdbTitleRecommendationsLimit)
		out.Similar = &similar
	}
	return out
}

func trimPersonDetails(details *tmdb.PersonDetails) tmdb.PersonDetails {
	if details == nil {
		return tmdb.PersonDetails{}
	}
	out := *details
	out.CombinedCredits = trimCreditCollection(out.CombinedCredits, tmdbPersonCreditsLimit, tmdbPersonCreditsLimit)
	if out.MovieCredits != nil {
		credits := trimTitlePage(out.MovieCredits, tmdbPersonCreditsPageLimit)
		out.MovieCredits = &credits
	}
	if out.TVCredits != nil {
		credits := trimTitlePage(out.TVCredits, tmdbPersonCreditsPageLimit)
		out.TVCredits = &credits
	}
	out.Images = trimTMDBImages(out.Images, tmdbTitleImagesLimit)
	return out
}

func validateReferenceKindMedia(kind string, mediaType string) (tmdb.MediaType, error) {
	switch kind {
	case "genres":
		return parseTMDBMediaType(mediaType, tmdb.MediaTypeMovie, tmdb.MediaTypeTV)
	case "configuration":
		if strings.TrimSpace(mediaType) != "" {
			return "", fmt.Errorf("media_type is not allowed for configuration")
		}
		return "", nil
	default:
		return "", fmt.Errorf("invalid reference kind: %s", kind)
	}
}

func normalizeTMDBIntList(values []int) ([]int, error) {
	if len(values) == 0 {
		return nil, nil
	}
	if len(values) > tmdbMaxLimit {
		return nil, fmt.Errorf("too many values: max %d", tmdbMaxLimit)
	}
	seen := make(map[int]struct{}, len(values))
	out := make([]int, 0, len(values))
	for _, value := range values {
		if value < 1 {
			return nil, fmt.Errorf("value must be positive")
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	sort.Ints(out)
	return out, nil
}
