package metadata

import (
	"context"
	"sync"
	"time"

	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/logging"
)

const (
	refreshInterval    = 1 * time.Hour // Check for stale content every hour
	batchSize          = 50            // Process 50 stale items per run
	refreshConcurrency = 5             // Concurrent refreshes
)

// Refresher handles background refresh of airing/upcoming content
type Refresher struct {
	service *Service
	db      postgres.Querier
	logger  *logging.Logger

	stopCh chan struct{}
	wg     sync.WaitGroup
}

func NewRefresher(service *Service, db postgres.Querier, logger *logging.Logger) *Refresher {
	return &Refresher{
		service: service,
		db:      db,
		logger:  logger,
		stopCh:  make(chan struct{}),
	}
}

// Start begins the background refresh loop
func (r *Refresher) Start(ctx context.Context) {
	r.logger.Info("Starting metadata refresher", "interval", refreshInterval)

	// Initial refresh
	r.refreshStaleContent(ctx)

	ticker := time.NewTicker(refreshInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			r.logger.Info("Metadata refresher stopping (context cancelled)")
			return
		case <-r.stopCh:
			r.logger.Info("Metadata refresher stopping (stop called)")
			return
		case <-ticker.C:
			r.refreshStaleContent(ctx)
		}
	}
}

// Stop gracefully stops the refresher
func (r *Refresher) Stop() {
	close(r.stopCh)
	r.wg.Wait()
}

// refreshStaleContent finds and refreshes stale airing/upcoming content
func (r *Refresher) refreshStaleContent(ctx context.Context) {
	r.logger.Debug("Checking for stale metadata")

	// Get stale airing/upcoming content from PostgreSQL
	staleItems, err := r.db.GetStaleAiringMetadata(ctx, int32(batchSize))
	if err != nil {
		r.logger.Error("Failed to get stale metadata", "error", err)
		return
	}

	if len(staleItems) == 0 {
		r.logger.Debug("No stale metadata to refresh")
		return
	}

	r.logger.Info("Refreshing stale metadata", "count", len(staleItems))

	// Use semaphore for concurrency control
	sem := make(chan struct{}, refreshConcurrency)
	var wg sync.WaitGroup

	for _, item := range staleItems {
		wg.Add(1)
		sem <- struct{}{} // Acquire

		go func(cached postgres.TitleMetadataCache) {
			defer wg.Done()
			defer func() { <-sem }() // Release

			r.refreshItem(ctx, cached)
		}(item)
	}

	wg.Wait()
	r.logger.Info("Completed metadata refresh cycle", "processed", len(staleItems))
}

// refreshItem refreshes a single cached item
func (r *Refresher) refreshItem(ctx context.Context, cached postgres.TitleMetadataCache) {
	r.logger.Debug("Refreshing item",
		"provider", cached.Provider,
		"id", cached.ProviderID)

	// Force refresh from provider (bypass cache)
	newData, err := r.service.fetchFromProvider(ctx, cached.Provider, cached.ProviderID, cached.TitleType)
	if err != nil {
		r.logger.Warn("Failed to refresh item",
			"provider", cached.Provider,
			"id", cached.ProviderID,
			"error", err)
		return
	}

	// Update PostgreSQL
	if err := r.service.storeInPostgres(ctx, newData); err != nil {
		r.logger.Error("Failed to update PostgreSQL", "error", err)
		return
	}

	// Update Redis
	cacheKey := RedisKey(cached.Provider, cached.ProviderID, cached.TitleType)
	r.service.warmRedis(ctx, cacheKey, newData)

	r.logger.Debug("Successfully refreshed item",
		"provider", cached.Provider,
		"id", cached.ProviderID,
		"new_status", newData.Status)
}

// shouldRefresh determines if cached metadata should be refreshed
// This is used when serving data to decide if async refresh is needed
func shouldRefresh(cached *TitleMetadata) bool {
	// Completed content: never refresh
	if cached.Status == "completed" || cached.Status == "released" {
		return false
	}

	// Airing content: refresh if next airing time passed
	if cached.NextAiring != nil && time.Now().After(*cached.NextAiring) {
		return true
	}

	// Upcoming content: refresh weekly
	if cached.Status == "upcoming" {
		return time.Since(cached.FetchedAt) > 7*24*time.Hour
	}

	// Airing without next_airing: refresh daily
	if cached.Status == "airing" && cached.NextAiring == nil {
		return time.Since(cached.FetchedAt) > 24*time.Hour
	}

	return false
}
