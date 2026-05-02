package discover

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/vasujain275/milo/internal/logging"
)

const (
	defaultSourceRefreshInterval = 24 * time.Hour
	defaultSourceRefreshTimeout  = 60 * time.Second
	defaultSourceLockTTL         = 10 * time.Minute
	defaultTMDBSourceSpacing     = 250 * time.Millisecond
	defaultAniListSourceSpacing  = 1 * time.Second
)

type SourceCacheSpec struct {
	Name     string
	CacheKey func() string
	Refresh  func(context.Context) error
}

type SourceCacheRefresher struct {
	redis          *redis.Client
	logger         *logging.Logger
	sources        []SourceCacheSpec
	interval       time.Duration
	refreshTimeout time.Duration
	lockTTL        time.Duration
	wait           func(context.Context, time.Duration) bool
}

func NewSourceCacheRefresher(redisClient *redis.Client, logger *logging.Logger, sources []SourceCacheSpec) *SourceCacheRefresher {
	return &SourceCacheRefresher{
		redis:          redisClient,
		logger:         logger,
		sources:        sources,
		interval:       defaultSourceRefreshInterval,
		refreshTimeout: defaultSourceRefreshTimeout,
		lockTTL:        defaultSourceLockTTL,
		wait:           waitForDuration,
	}
}

func (r *SourceCacheRefresher) WarmMissing(ctx context.Context) {
	for _, source := range r.sources {
		cacheKey := source.CacheKey()
		exists, err := r.redis.Exists(ctx, cacheKey).Result()
		if err != nil {
			r.logger.Warn("failed to check source cache presence", "source", source.Name, "key", cacheKey, "error", err)
			continue
		}
		if exists > 0 {
			r.logger.Debug("source cache already present, skipping startup warm", "source", source.Name, "key", cacheKey)
			continue
		}

		if r.refreshSource(ctx, source, "startup_missing") {
			r.pace(ctx, source)
		}
	}
}

func (r *SourceCacheRefresher) Start(ctx context.Context) {
	r.logger.Info("starting discover source cache refresher", "interval", r.interval.String())

	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			r.logger.Info("discover source cache refresher stopped")
			return
		case <-ticker.C:
			r.RefreshAll(ctx)
		}
	}
}

func (r *SourceCacheRefresher) RefreshAll(ctx context.Context) {
	for _, source := range r.sources {
		if r.refreshSource(ctx, source, "scheduled") {
			r.pace(ctx, source)
		}
	}
}

func (r *SourceCacheRefresher) pace(ctx context.Context, source SourceCacheSpec) {
	if delay := sourceWarmSpacing(source.Name); delay > 0 {
		_ = r.wait(ctx, delay)
	}
}

func (r *SourceCacheRefresher) refreshSource(ctx context.Context, source SourceCacheSpec, reason string) bool {
	cacheKey := source.CacheKey()
	lockKey := sourceLockKey(cacheKey)
	acquired, err := r.redis.SetNX(ctx, lockKey, reason, r.lockTTL).Result()
	if err != nil {
		r.logger.Warn("failed to acquire source refresh lock", "source", source.Name, "key", cacheKey, "error", err)
		return false
	}
	if !acquired {
		r.logger.Debug("source refresh already in progress elsewhere", "source", source.Name, "key", cacheKey)
		return false
	}
	defer func() {
		if err := r.redis.Del(context.Background(), lockKey).Err(); err != nil && !errors.Is(err, redis.Nil) {
			r.logger.Warn("failed to release source refresh lock", "source", source.Name, "key", cacheKey, "error", err)
		}
	}()

	refreshCtx, cancel := context.WithTimeout(ctx, r.refreshTimeout)
	defer cancel()

	if err := source.Refresh(refreshCtx); err != nil {
		r.logger.Warn("source cache refresh failed", "source", source.Name, "key", cacheKey, "reason", reason, "error", err)
		return true
	}

	r.logger.Info("source cache refreshed", "source", source.Name, "key", cacheKey, "reason", reason)
	return true
}

func sourceWarmSpacing(sourceName string) time.Duration {
	switch {
	case strings.HasPrefix(sourceName, "anilist_"):
		return defaultAniListSourceSpacing
	case strings.HasPrefix(sourceName, "tmdb_"):
		return defaultTMDBSourceSpacing
	default:
		return 0
	}
}

func waitForDuration(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return true
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func sourceLockKey(cacheKey string) string {
	return cacheKey + ":refresh_lock"
}
