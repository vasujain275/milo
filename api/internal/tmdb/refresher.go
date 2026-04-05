package tmdb

import (
	"context"
	"sync"
	"time"

	"github.com/vasujain275/milo/internal/logging"
)

const (
	// Default refresh interval for cache
	defaultRefreshInterval = 2 * time.Hour
)

// Genre IDs for movies and TV shows
var (
	movieGenres = map[string]int{
		"action":   28,
		"comedy":   35,
		"drama":    18,
		"horror":   27,
		"romance":  10749,
		"scifi":    878,
		"thriller": 53,
		"fantasy":  14,
	}

	tvGenres = map[string]int{
		"action":   28,
		"comedy":   35,
		"drama":    18,
		"horror":   27,
		"romance":  10749,
		"scifi":    878,
		"thriller": 53,
		"fantasy":  14,
	}
)

// CacheRefresher periodically refreshes TMDB discover caches
type CacheRefresher struct {
	cachedClient *CachedClient
	logger       *logging.Logger
	interval     time.Duration
}

// NewCacheRefresher creates a new cache refresher with default 2-hour interval
func NewCacheRefresher(cachedClient *CachedClient, logger *logging.Logger) *CacheRefresher {
	return &CacheRefresher{
		cachedClient: cachedClient,
		logger:       logger,
		interval:     defaultRefreshInterval,
	}
}

// Start begins the background refresh loop. Call in a goroutine.
// Stops when ctx is cancelled.
func (r *CacheRefresher) Start(ctx context.Context) {
	r.logger.Info("Starting cache refresher", "interval", r.interval.String())

	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	// Perform initial refresh
	r.RefreshAll(ctx)

	for {
		select {
		case <-ctx.Done():
			r.logger.Info("Cache refresher stopped")
			return
		case <-ticker.C:
			r.RefreshAll(ctx)
		}
	}
}

// RefreshAll manually triggers a refresh of all caches
func (r *CacheRefresher) RefreshAll(ctx context.Context) {
	r.logger.Info("Starting cache refresh cycle")
	startTime := time.Now()

	var wg sync.WaitGroup

	// Refresh movie genres
	for genreName, genreID := range movieGenres {
		wg.Add(1)
		go func(name string, id int) {
			defer wg.Done()
			r.logger.Debug("Refreshing movie genre", "genre", name, "id", id)
			_, err := r.cachedClient.GetPopularMoviesByGenre(ctx, id)
			if err != nil {
				r.logger.Error("Failed to refresh movie genre", "genre", name, "error", err)
			} else {
				r.logger.Debug("Successfully refreshed movie genre", "genre", name)
			}
		}(genreName, genreID)
	}

	// Refresh TV show genres
	for genreName, genreID := range tvGenres {
		wg.Add(1)
		go func(name string, id int) {
			defer wg.Done()
			r.logger.Debug("Refreshing TV show genre", "genre", name, "id", id)
			_, err := r.cachedClient.GetPopularTVShowsByGenre(ctx, id)
			if err != nil {
				r.logger.Error("Failed to refresh TV show genre", "genre", name, "error", err)
			} else {
				r.logger.Debug("Successfully refreshed TV show genre", "genre", name)
			}
		}(genreName, genreID)
	}

	// Refresh anime
	wg.Add(1)
	go func() {
		defer wg.Done()
		r.logger.Debug("Refreshing anime")
		_, err := r.cachedClient.GetPopularAnime(ctx)
		if err != nil {
			r.logger.Error("Failed to refresh anime", "error", err)
		} else {
			r.logger.Debug("Successfully refreshed anime")
		}
	}()

	// Wait for all refreshes to complete
	wg.Wait()

	duration := time.Since(startTime)
	r.logger.Info("Cache refresh cycle completed", "duration", duration.String())
}
