package anilist

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/vasujain275/milo/internal/logging"
)

// CachedClient wraps the AniList Client with Redis caching
type CachedClient struct {
	client *Client
	redis  *redis.Client
	logger *logging.Logger
}

// Ensure CachedClient implements AniListClient
var _ AniListClient = (*CachedClient)(nil)

// NewCachedClient creates a new cached AniList client
func NewCachedClient(client *Client, redis *redis.Client, logger *logging.Logger) *CachedClient {
	return &CachedClient{
		client: client,
		redis:  redis,
		logger: logger,
	}
}

// GetAnimeByID fetches anime metadata by AniList ID with Redis caching
func (cc *CachedClient) GetAnimeByID(ctx context.Context, id int) (*Media, error) {
	key := KeyAnimeByID(id)

	// Try cache first
	cached, err := cc.redis.Get(ctx, key).Result()
	if err == nil {
		var media Media
		if err := json.Unmarshal([]byte(cached), &media); err == nil {
			cc.logger.Info("cache hit for anime", "id", id)
			return &media, nil
		}
		cc.logger.Warn("failed to unmarshal cached anime", "error", err)
	} else if !errors.Is(err, redis.Nil) {
		cc.logger.Warn("redis get failed", "key", key, "error", err)
	}

	// Cache miss - fetch from API
	media, err := cc.client.GetAnimeByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Store detail cache synchronously so downstream metadata fetches can reuse it immediately.
	cc.cacheMedia(ctx, key, media, TTLAnimeMetadata)

	return media, nil
}

// SearchAnime searches for anime by query string with Redis caching
func (cc *CachedClient) SearchAnime(ctx context.Context, query string, page, perPage int) (*Page, error) {
	key := KeySearchAnime(query, page, perPage)

	// Try cache first
	cached, err := cc.redis.Get(ctx, key).Result()
	if err == nil {
		var pageData Page
		if err := json.Unmarshal([]byte(cached), &pageData); err == nil {
			cc.logger.Info("cache hit for search", "query", query, "page", page)
			return &pageData, nil
		}
		cc.logger.Warn("failed to unmarshal cached search results", "error", err)
	} else if !errors.Is(err, redis.Nil) {
		cc.logger.Warn("redis get failed", "key", key, "error", err)
	}

	// Cache miss - fetch from API
	pageData, err := cc.client.SearchAnime(ctx, query, page, perPage)
	if err != nil {
		return nil, err
	}

	// Store in cache (fire-and-forget)
	go cc.cachePage(context.Background(), key, pageData, TTLSearchResults)

	return pageData, nil
}

// GetPopularAnime fetches popular anime with Redis caching
func (cc *CachedClient) GetPopularAnime(ctx context.Context, page, perPage int) (*Page, error) {
	key := KeyPopularAnime(page, perPage)

	// Try cache first
	cached, err := cc.redis.Get(ctx, key).Result()
	if err == nil {
		var pageData Page
		if err := json.Unmarshal([]byte(cached), &pageData); err == nil {
			cc.logger.Info("cache hit for popular anime", "page", page)
			return &pageData, nil
		}
		cc.logger.Warn("failed to unmarshal cached popular anime", "error", err)
	} else if !errors.Is(err, redis.Nil) {
		cc.logger.Warn("redis get failed", "key", key, "error", err)
	}

	// Cache miss - fetch from API
	pageData, err := cc.client.GetPopularAnime(ctx, page, perPage)
	if err != nil {
		return nil, err
	}

	// Store in cache synchronously so background refreshes fully populate before returning.
	cc.cachePage(ctx, key, pageData, TTLPopularAnime)

	return pageData, nil
}

// GetSeasonalAnime fetches anime for a specific season with Redis caching
func (cc *CachedClient) GetSeasonalAnime(ctx context.Context, year int, season string, page, perPage int) (*Page, error) {
	key := KeySeasonalAnime(year, season, page, perPage)

	// Try cache first
	cached, err := cc.redis.Get(ctx, key).Result()
	if err == nil {
		var pageData Page
		if err := json.Unmarshal([]byte(cached), &pageData); err == nil {
			cc.logger.Info("cache hit for seasonal anime", "year", year, "season", season, "page", page)
			return &pageData, nil
		}
		cc.logger.Warn("failed to unmarshal cached seasonal anime", "error", err)
	} else if !errors.Is(err, redis.Nil) {
		cc.logger.Warn("redis get failed", "key", key, "error", err)
	}

	// Cache miss - fetch from API
	pageData, err := cc.client.GetSeasonalAnime(ctx, year, season, page, perPage)
	if err != nil {
		return nil, err
	}

	// Store in cache synchronously so background refreshes fully populate before returning.
	cc.cachePage(ctx, key, pageData, TTLSeasonalAnime)

	return pageData, nil
}

// GetTrendingAnime fetches currently trending anime with Redis caching
func (cc *CachedClient) GetTrendingAnime(ctx context.Context, page, perPage int) (*Page, error) {
	key := KeyTrendingAnime(page, perPage)

	// Try cache first
	cached, err := cc.redis.Get(ctx, key).Result()
	if err == nil {
		var pageData Page
		if err := json.Unmarshal([]byte(cached), &pageData); err == nil {
			cc.logger.Info("cache hit for trending anime", "page", page)
			return &pageData, nil
		}
		cc.logger.Warn("failed to unmarshal cached trending anime", "error", err)
	} else if !errors.Is(err, redis.Nil) {
		cc.logger.Warn("redis get failed", "key", key, "error", err)
	}

	// Cache miss - fetch from API
	pageData, err := cc.client.GetTrendingAnime(ctx, page, perPage)
	if err != nil {
		return nil, err
	}

	// Store in cache synchronously so background refreshes fully populate before returning.
	cc.cachePage(ctx, key, pageData, TTLTrendingAnime)

	return pageData, nil
}

// WarmCache pre-fetches popular and trending anime to populate the cache
func (cc *CachedClient) WarmCache(ctx context.Context) error {
	cc.logger.Info("warming AniList cache")

	// Fetch first page of popular anime
	if _, err := cc.GetPopularAnime(ctx, 1, 20); err != nil {
		cc.logger.Warn("failed to warm cache for popular anime", "error", err)
	}

	// Fetch first page of trending anime
	if _, err := cc.GetTrendingAnime(ctx, 1, 20); err != nil {
		cc.logger.Warn("failed to warm cache for trending anime", "error", err)
	}

	// Get current season and warm that cache
	year, season := CurrentSeason()
	if _, err := cc.GetSeasonalAnime(ctx, year, season, 1, 20); err != nil {
		cc.logger.Warn("failed to warm cache for seasonal anime", "year", year, "season", season, "error", err)
	}

	cc.logger.Info("cache warming complete")
	return nil
}

// cacheMedia stores a Media object in Redis with TTL (internal helper)
func (cc *CachedClient) cacheMedia(ctx context.Context, key string, media *Media, ttl time.Duration) {
	data, err := json.Marshal(media)
	if err != nil {
		cc.logger.Warn("failed to marshal media for cache", "error", err)
		return
	}

	if err := cc.redis.Set(ctx, key, data, ttl).Err(); err != nil {
		cc.logger.Warn("failed to cache media", "key", key, "error", err)
	} else {
		cc.logger.Info("cached media", "key", key)
	}
}

// cachePage stores a Page object in Redis with TTL (internal helper)
func (cc *CachedClient) cachePage(ctx context.Context, key string, page *Page, ttl time.Duration) {
	data, err := json.Marshal(page)
	if err != nil {
		cc.logger.Warn("failed to marshal page for cache", "error", err)
		return
	}

	if err := cc.redis.Set(ctx, key, data, ttl).Err(); err != nil {
		cc.logger.Warn("failed to cache page", "key", key, "error", err)
	} else {
		cc.logger.Info("cached page", "key", key, "count", len(page.Media))
	}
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
