package tmdb

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/redis/go-redis/v9"
	"github.com/vasujain275/milo/internal/logging"
)

// CachedClient wraps the TMDB Client with Redis caching
type CachedClient struct {
	client *Client
	redis  *redis.Client
	logger *logging.Logger
}

// NewCachedClient creates a new cached TMDB client
func NewCachedClient(client *Client, redis *redis.Client, logger *logging.Logger) *CachedClient {
	return &CachedClient{
		client: client,
		redis:  redis,
		logger: logger,
	}
}

// GetPopularMoviesByGenre fetches popular movies with Redis caching
func (cc *CachedClient) GetPopularMoviesByGenre(ctx context.Context, genreID int) ([]Movie, error) {
	key := KeyDiscoverMovie(genreID)

	// Try cache first
	cached, err := cc.redis.Get(ctx, key).Result()
	if err == nil {
		var movies []Movie
		if err := json.Unmarshal([]byte(cached), &movies); err == nil {
			cc.logger.Info("cache hit for movies", "genre_id", genreID, "count", len(movies))
			return movies, nil
		}
		cc.logger.Warn("failed to unmarshal cached movies", "error", err)
	} else if !errors.Is(err, redis.Nil) {
		cc.logger.Warn("redis get failed", "key", key, "error", err)
	}

	// Cache miss - fetch from API
	movies, err := cc.client.GetPopularMoviesByGenre(ctx, genreID)
	if err != nil {
		return nil, err
	}

	// Store in cache synchronously so background refreshes fully populate before returning.
	cc.cacheMovies(ctx, key, movies)

	return movies, nil
}

// GetPopularTVShowsByGenre fetches popular TV shows with Redis caching
func (cc *CachedClient) GetPopularTVShowsByGenre(ctx context.Context, genreID int) ([]TVShow, error) {
	key := KeyDiscoverTV(genreID)

	// Try cache first
	cached, err := cc.redis.Get(ctx, key).Result()
	if err == nil {
		var shows []TVShow
		if err := json.Unmarshal([]byte(cached), &shows); err == nil {
			cc.logger.Info("cache hit for TV shows", "genre_id", genreID, "count", len(shows))
			return shows, nil
		}
		cc.logger.Warn("failed to unmarshal cached TV shows", "error", err)
	} else if !errors.Is(err, redis.Nil) {
		cc.logger.Warn("redis get failed", "key", key, "error", err)
	}

	// Cache miss - fetch from API
	shows, err := cc.client.GetPopularTVShowsByGenre(ctx, genreID)
	if err != nil {
		return nil, err
	}

	// Store in cache synchronously so background refreshes fully populate before returning.
	cc.cacheTVShows(ctx, key, shows)

	return shows, nil
}

// GetPopularAnime fetches popular anime with Redis caching
func (cc *CachedClient) GetPopularAnime(ctx context.Context) ([]TVShow, error) {
	key := KeyDiscoverAnime()

	// Try cache first
	cached, err := cc.redis.Get(ctx, key).Result()
	if err == nil {
		var shows []TVShow
		if err := json.Unmarshal([]byte(cached), &shows); err == nil {
			cc.logger.Info("cache hit for anime", "count", len(shows))
			return shows, nil
		}
		cc.logger.Warn("failed to unmarshal cached anime", "error", err)
	} else if !errors.Is(err, redis.Nil) {
		cc.logger.Warn("redis get failed", "key", key, "error", err)
	}

	// Cache miss - fetch from API
	shows, err := cc.client.GetPopularAnime(ctx)
	if err != nil {
		return nil, err
	}

	// Store in cache synchronously so background refreshes fully populate before returning.
	cc.cacheTVShows(ctx, key, shows)

	return shows, nil
}

// GetMovieByID fetches detailed movie info with Redis caching
func (cc *CachedClient) GetMovieByID(ctx context.Context, id int) (*MovieDetails, error) {
	key := KeyMovieDetails(id)

	// Try cache first
	cached, err := cc.redis.Get(ctx, key).Result()
	if err == nil {
		var movie MovieDetails
		if err := json.Unmarshal([]byte(cached), &movie); err == nil {
			cc.logger.Info("cache hit for movie details", "id", id)
			return &movie, nil
		}
		cc.logger.Warn("failed to unmarshal cached movie details", "error", err)
	} else if !errors.Is(err, redis.Nil) {
		cc.logger.Warn("redis get failed", "key", key, "error", err)
	}

	// Cache miss - fetch from API
	movie, err := cc.client.GetMovieByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Store detail cache synchronously so downstream metadata fetches can reuse it immediately.
	cc.cacheMovieDetails(ctx, key, movie)

	return movie, nil
}

// GetTVShowByID fetches detailed TV show info with Redis caching
func (cc *CachedClient) GetTVShowByID(ctx context.Context, id int) (*TVShowDetails, error) {
	key := KeyTVShowDetails(id)

	// Try cache first
	cached, err := cc.redis.Get(ctx, key).Result()
	if err == nil {
		var show TVShowDetails
		if err := json.Unmarshal([]byte(cached), &show); err == nil {
			cc.logger.Info("cache hit for TV show details", "id", id)
			return &show, nil
		}
		cc.logger.Warn("failed to unmarshal cached TV show details", "error", err)
	} else if !errors.Is(err, redis.Nil) {
		cc.logger.Warn("redis get failed", "key", key, "error", err)
	}

	// Cache miss - fetch from API
	show, err := cc.client.GetTVShowByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Store detail cache synchronously so downstream metadata fetches can reuse it immediately.
	cc.cacheTVShowDetails(ctx, key, show)

	return show, nil
}

// WarmCache pre-fetches critical genres to populate the cache
func (cc *CachedClient) WarmCache(ctx context.Context) error {
	cc.logger.Info("warming TMDB cache")

	// Critical movie genres
	movieGenres := []int{28, 35, 18, 27, 878} // action, comedy, drama, horror, sci-fi

	// Critical TV genres
	tvGenres := []int{10759, 35, 18, 9648} // action & adventure, comedy, drama, mystery

	// Fetch movies
	for _, genreID := range movieGenres {
		if _, err := cc.GetPopularMoviesByGenre(ctx, genreID); err != nil {
			cc.logger.Warn("failed to warm cache for movie genre", "genre_id", genreID, "error", err)
			// Continue warming other genres even if one fails
		}
	}

	// Fetch TV shows
	for _, genreID := range tvGenres {
		if _, err := cc.GetPopularTVShowsByGenre(ctx, genreID); err != nil {
			cc.logger.Warn("failed to warm cache for TV genre", "genre_id", genreID, "error", err)
		}
	}

	// Fetch anime
	if _, err := cc.GetPopularAnime(ctx); err != nil {
		cc.logger.Warn("failed to warm cache for anime", "error", err)
	}

	cc.logger.Info("cache warming complete")
	return nil
}

// cacheMovies stores movies in Redis with TTL (internal helper)
func (cc *CachedClient) cacheMovies(ctx context.Context, key string, movies []Movie) {
	data, err := json.Marshal(movies)
	if err != nil {
		cc.logger.Warn("failed to marshal movies for cache", "error", err)
		return
	}

	if err := cc.redis.Set(ctx, key, data, TTLDiscoverResults).Err(); err != nil {
		cc.logger.Warn("failed to cache movies", "key", key, "error", err)
	} else {
		cc.logger.Info("cached movies", "key", key, "count", len(movies))
	}
}

// cacheTVShows stores TV shows in Redis with TTL (internal helper)
func (cc *CachedClient) cacheTVShows(ctx context.Context, key string, shows []TVShow) {
	data, err := json.Marshal(shows)
	if err != nil {
		cc.logger.Warn("failed to marshal TV shows for cache", "error", err)
		return
	}

	if err := cc.redis.Set(ctx, key, data, TTLDiscoverResults).Err(); err != nil {
		cc.logger.Warn("failed to cache TV shows", "key", key, "error", err)
	} else {
		cc.logger.Info("cached TV shows", "key", key, "count", len(shows))
	}
}

// cacheMovieDetails stores movie details in Redis with TTL (internal helper)
func (cc *CachedClient) cacheMovieDetails(ctx context.Context, key string, movie *MovieDetails) {
	data, err := json.Marshal(movie)
	if err != nil {
		cc.logger.Warn("failed to marshal movie details for cache", "error", err)
		return
	}

	if err := cc.redis.Set(ctx, key, data, TTLTitleMetadata).Err(); err != nil {
		cc.logger.Warn("failed to cache movie details", "key", key, "error", err)
	} else {
		cc.logger.Info("cached movie details", "key", key, "id", movie.ID)
	}
}

// cacheTVShowDetails stores TV show details in Redis with TTL (internal helper)
func (cc *CachedClient) cacheTVShowDetails(ctx context.Context, key string, show *TVShowDetails) {
	data, err := json.Marshal(show)
	if err != nil {
		cc.logger.Warn("failed to marshal TV show details for cache", "error", err)
		return
	}

	if err := cc.redis.Set(ctx, key, data, TTLTitleMetadata).Err(); err != nil {
		cc.logger.Warn("failed to cache TV show details", "key", key, "error", err)
	} else {
		cc.logger.Info("cached TV show details", "key", key, "id", show.ID)
	}
}
