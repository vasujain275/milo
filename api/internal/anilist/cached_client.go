package anilist

import (
	"context"
	"encoding/json"
	"time"

	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/providercache"
)

type providerCache interface {
	GetOrFetch(ctx context.Context, req providercache.Request, fetch func(context.Context) (any, error)) (json.RawMessage, error)
}

// CachedClient wraps the AniList Client with provider cache-backed lookups.
type CachedClient struct {
	raw    *Client
	cache  providerCache
	logger *logging.Logger
}

// Ensure CachedClient implements AniListClient.
var _ AniListClient = (*CachedClient)(nil)

var anilistCacheStaleTTL = 7 * 24 * time.Hour

// NewCachedClient creates a new cached AniList client.
func NewCachedClient(client *Client, cache providerCache, logger *logging.Logger) *CachedClient {
	return &CachedClient{raw: client, cache: cache, logger: logger}
}

type animeDetailRequestParams struct {
	ID int `json:"id"`
}

type animeSearchRequestParams struct {
	Query       string `json:"query"`
	Page        int    `json:"page"`
	PerPage     int    `json:"per_page"`
	AdultPolicy string `json:"adult_policy"`
}

type animeSeasonalRequestParams struct {
	Year        int    `json:"year"`
	Season      string `json:"season"`
	Page        int    `json:"page"`
	PerPage     int    `json:"per_page"`
	AdultPolicy string `json:"adult_policy"`
}

type animeListRequestParams struct {
	Page        int    `json:"page"`
	PerPage     int    `json:"per_page"`
	AdultPolicy string `json:"adult_policy"`
}

func normalizePageParams(page, perPage int) (int, int) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 50 {
		perPage = 20
	}
	return page, perPage
}

// GetAnimeByID fetches anime metadata by AniList ID with provider cache lookup.
func (cc *CachedClient) GetAnimeByID(ctx context.Context, id int) (*Media, error) {
	raw, err := cc.cache.GetOrFetch(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "anime.detail",
		Params:    animeDetailRequestParams{ID: id},
		TTL:       TTLAnimeMetadata,
		StaleTTL:  &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetAnimeByID(ctx, id)
	})
	if err != nil {
		return nil, err
	}

	var media Media
	if err := json.Unmarshal(raw, &media); err != nil {
		return nil, err
	}
	return &media, nil
}

// SearchAnime searches for anime by query string with provider cache lookup.
func (cc *CachedClient) SearchAnime(ctx context.Context, query string, page, perPage int) (*Page, error) {
	page, perPage = normalizePageParams(page, perPage)

	raw, err := cc.cache.GetOrFetch(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "anime.search",
		Params: animeSearchRequestParams{
			Query:       query,
			Page:        page,
			PerPage:     perPage,
			AdultPolicy: "allow",
		},
		TTL:      TTLSearchResults,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.SearchAnime(ctx, query, page, perPage)
	})
	if err != nil {
		return nil, err
	}

	var pageData Page
	if err := json.Unmarshal(raw, &pageData); err != nil {
		return nil, err
	}
	return &pageData, nil
}

// GetPopularAnime fetches popular anime with provider cache lookup.
func (cc *CachedClient) GetPopularAnime(ctx context.Context, page, perPage int) (*Page, error) {
	page, perPage = normalizePageParams(page, perPage)

	raw, err := cc.cache.GetOrFetch(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "anime.popular",
		Params: animeListRequestParams{
			Page:        page,
			PerPage:     perPage,
			AdultPolicy: "allow",
		},
		TTL:      TTLPopularAnime,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetPopularAnime(ctx, page, perPage)
	})
	if err != nil {
		return nil, err
	}

	var pageData Page
	if err := json.Unmarshal(raw, &pageData); err != nil {
		return nil, err
	}
	return &pageData, nil
}

// GetSeasonalAnime fetches anime for a specific season with provider cache lookup.
func (cc *CachedClient) GetSeasonalAnime(ctx context.Context, year int, season string, page, perPage int) (*Page, error) {
	page, perPage = normalizePageParams(page, perPage)

	raw, err := cc.cache.GetOrFetch(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "anime.seasonal",
		Params: animeSeasonalRequestParams{
			Year:        year,
			Season:      season,
			Page:        page,
			PerPage:     perPage,
			AdultPolicy: "allow",
		},
		TTL:      TTLSeasonalAnime,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetSeasonalAnime(ctx, year, season, page, perPage)
	})
	if err != nil {
		return nil, err
	}

	var pageData Page
	if err := json.Unmarshal(raw, &pageData); err != nil {
		return nil, err
	}
	return &pageData, nil
}

// GetTrendingAnime fetches currently trending anime with provider cache lookup.
func (cc *CachedClient) GetTrendingAnime(ctx context.Context, page, perPage int) (*Page, error) {
	page, perPage = normalizePageParams(page, perPage)

	raw, err := cc.cache.GetOrFetch(ctx, providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "anime.trending",
		Params: animeListRequestParams{
			Page:        page,
			PerPage:     perPage,
			AdultPolicy: "allow",
		},
		TTL:      TTLTrendingAnime,
		StaleTTL: &anilistCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetTrendingAnime(ctx, page, perPage)
	})
	if err != nil {
		return nil, err
	}

	var pageData Page
	if err := json.Unmarshal(raw, &pageData); err != nil {
		return nil, err
	}
	return &pageData, nil
}

// WarmCache pre-fetches popular, trending, and seasonal anime to populate the cache.
func (cc *CachedClient) WarmCache(ctx context.Context) error {
	cc.logger.Info("warming AniList cache")

	if _, err := cc.GetPopularAnime(ctx, 1, 20); err != nil {
		cc.logger.Warn("failed to warm cache for popular anime", "error", err)
	}

	if _, err := cc.GetTrendingAnime(ctx, 1, 20); err != nil {
		cc.logger.Warn("failed to warm cache for trending anime", "error", err)
	}

	year, season := CurrentSeason()
	if _, err := cc.GetSeasonalAnime(ctx, year, season, 1, 20); err != nil {
		cc.logger.Warn("failed to warm cache for seasonal anime", "year", year, "season", season, "error", err)
	}

	cc.logger.Info("cache warming complete")
	return nil
}

func CurrentSeason() (int, string) {
	now := time.Now().UTC()
	year := now.Year()
	switch m := now.Month(); {
	case m >= 1 && m <= 3:
		return year, SeasonWinter
	case m >= 4 && m <= 6:
		return year, SeasonSpring
	case m >= 7 && m <= 9:
		return year, SeasonSummer
	default:
		return year, SeasonFall
	}
}
