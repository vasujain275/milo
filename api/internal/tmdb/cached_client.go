package tmdb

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

// CachedClient wraps the TMDB Client with provider cache-backed lookups.
type CachedClient struct {
	raw    *Client
	cache  providerCache
	logger *logging.Logger
}

// NewCachedClient creates a new cached TMDB client.
func NewCachedClient(client *Client, cache providerCache, logger *logging.Logger) *CachedClient {
	return &CachedClient{raw: client, cache: cache, logger: logger}
}

type genreRequestParams struct {
	GenreID int `json:"genre_id"`
}

type idRequestParams struct {
	ID int `json:"id"`
}

var tmdbCacheStaleTTL = 7 * 24 * time.Hour

// GetPopularMoviesByGenre fetches popular movies with provider cache lookup.
func (cc *CachedClient) GetPopularMoviesByGenre(ctx context.Context, genreID int) ([]Movie, error) {
	raw, err := cc.cache.GetOrFetch(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "discover.movie.by_genre",
		Params:    genreRequestParams{GenreID: genreID},
		TTL:       TTLDiscoverResults,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetPopularMoviesByGenre(ctx, genreID)
	})
	if err != nil {
		return nil, err
	}

	var movies []Movie
	if err := json.Unmarshal(raw, &movies); err != nil {
		return nil, err
	}
	return movies, nil
}

// GetPopularTVShowsByGenre fetches popular TV shows with provider cache lookup.
func (cc *CachedClient) GetPopularTVShowsByGenre(ctx context.Context, genreID int) ([]TVShow, error) {
	raw, err := cc.cache.GetOrFetch(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "discover.tv.by_genre",
		Params:    genreRequestParams{GenreID: genreID},
		TTL:       TTLDiscoverResults,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetPopularTVShowsByGenre(ctx, genreID)
	})
	if err != nil {
		return nil, err
	}

	var shows []TVShow
	if err := json.Unmarshal(raw, &shows); err != nil {
		return nil, err
	}
	return shows, nil
}

// GetPopularAnime fetches popular anime with provider cache lookup.
func (cc *CachedClient) GetPopularAnime(ctx context.Context) ([]TVShow, error) {
	raw, err := cc.cache.GetOrFetch(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "discover.tv.anime",
		Params:    struct{}{},
		TTL:       TTLDiscoverResults,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetPopularAnime(ctx)
	})
	if err != nil {
		return nil, err
	}

	var shows []TVShow
	if err := json.Unmarshal(raw, &shows); err != nil {
		return nil, err
	}
	return shows, nil
}

// GetMovieByID fetches detailed movie info with provider cache lookup.
func (cc *CachedClient) GetMovieByID(ctx context.Context, id int) (*MovieDetails, error) {
	raw, err := cc.cache.GetOrFetch(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "movie.detail",
		Params:    idRequestParams{ID: id},
		TTL:       TTLTitleMetadata,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetMovieByID(ctx, id)
	})
	if err != nil {
		return nil, err
	}

	var movie MovieDetails
	if err := json.Unmarshal(raw, &movie); err != nil {
		return nil, err
	}
	return &movie, nil
}

// GetTVShowByID fetches detailed TV show info with provider cache lookup.
func (cc *CachedClient) GetTVShowByID(ctx context.Context, id int) (*TVShowDetails, error) {
	raw, err := cc.cache.GetOrFetch(ctx, providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: "tv.detail",
		Params:    idRequestParams{ID: id},
		TTL:       TTLTitleMetadata,
		StaleTTL:  &tmdbCacheStaleTTL,
	}, func(ctx context.Context) (any, error) {
		return cc.raw.GetTVShowByID(ctx, id)
	})
	if err != nil {
		return nil, err
	}

	var show TVShowDetails
	if err := json.Unmarshal(raw, &show); err != nil {
		return nil, err
	}
	return &show, nil
}

// WarmCache pre-fetches critical genres to populate the cache.
func (cc *CachedClient) WarmCache(ctx context.Context) error {
	cc.logger.Info("warming TMDB cache")

	movieGenres := []int{28, 35, 18, 27, 878}
	tvGenres := []int{10759, 35, 18, 9648}

	for _, genreID := range movieGenres {
		if _, err := cc.GetPopularMoviesByGenre(ctx, genreID); err != nil {
			cc.logger.Warn("failed to warm cache for movie genre", "genre_id", genreID, "error", err)
		}
	}

	for _, genreID := range tvGenres {
		if _, err := cc.GetPopularTVShowsByGenre(ctx, genreID); err != nil {
			cc.logger.Warn("failed to warm cache for TV genre", "genre_id", genreID, "error", err)
		}
	}

	if _, err := cc.GetPopularAnime(ctx); err != nil {
		cc.logger.Warn("failed to warm cache for anime", "error", err)
	}

	cc.logger.Info("cache warming complete")
	return nil
}
