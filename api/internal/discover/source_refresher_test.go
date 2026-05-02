package discover

import (
	"context"
	"sync"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/vasujain275/milo/internal/anilist"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/providercache"
)

func TestSourceCacheRefresherWarmMissingOnlyRefreshesAbsentKeys(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	if err := redisClient.Set(ctx, "present-key", "cached", time.Hour).Err(); err != nil {
		t.Fatalf("seed present key: %v", err)
	}

	var refreshed []string
	refresher := NewSourceCacheRefresher(redisClient, logging.New("test"), []SourceCacheSpec{
		{
			Name:     "present",
			CacheKey: func() string { return "present-key" },
			Refresh: func(ctx context.Context) error {
				refreshed = append(refreshed, "present")
				return redisClient.Set(ctx, "present-key", "updated", time.Hour).Err()
			},
		},
		{
			Name:     "missing",
			CacheKey: func() string { return "missing-key" },
			Refresh: func(ctx context.Context) error {
				refreshed = append(refreshed, "missing")
				return redisClient.Set(ctx, "missing-key", "created", time.Hour).Err()
			},
		},
	})

	refresher.WarmMissing(ctx)

	if len(refreshed) != 1 || refreshed[0] != "missing" {
		t.Fatalf("refreshed = %v, want only missing", refreshed)
	}
	if got, err := redisClient.Get(ctx, "missing-key").Result(); err != nil || got != "created" {
		t.Fatalf("missing key not refreshed, got value=%q err=%v", got, err)
	}
}

func TestSourceCacheRefresherWarmMissingUsesAniListProviderCacheKey(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	req := providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: "anime.popular",
		Params: struct {
			Page        int    `json:"page"`
			PerPage     int    `json:"per_page"`
			AdultPolicy string `json:"adult_policy"`
		}{Page: 1, PerPage: 20, AdultPolicy: "allow"},
	}
	hash, err := providercache.RequestHash(req)
	if err != nil {
		t.Fatalf("RequestHash: %v", err)
	}
	if err := redisClient.Set(ctx, providercache.RedisKey(req.Provider, req.Operation, hash), []byte("cached"), time.Hour).Err(); err != nil {
		t.Fatalf("seed aniList cache: %v", err)
	}

	called := false
	refresher := NewSourceCacheRefresher(redisClient, logging.New("test"), []SourceCacheSpec{{
		Name:     "anilist_popular",
		CacheKey: func() string { return anilist.KeyPopularAnime(1, 20) },
		Refresh: func(context.Context) error {
			called = true
			return nil
		},
	}})

	refresher.WarmMissing(ctx)

	if called {
		t.Fatalf("expected AniList warm to skip when provider cache key exists")
	}
}

func TestSourceCacheRefresherWarmMissingPacesByProvider(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	var delays []time.Duration
	refresher := NewSourceCacheRefresher(redisClient, logging.New("test"), []SourceCacheSpec{
		{
			Name:     "tmdb_movie_action",
			CacheKey: func() string { return "tmdb-key" },
			Refresh:  func(context.Context) error { return nil },
		},
		{
			Name:     "anilist_popular",
			CacheKey: func() string { return "anilist-key" },
			Refresh:  func(context.Context) error { return nil },
		},
	})
	refresher.wait = func(_ context.Context, delay time.Duration) bool {
		delays = append(delays, delay)
		return true
	}

	refresher.WarmMissing(ctx)

	if len(delays) != 2 {
		t.Fatalf("delays = %v, want 2 paced sleeps", delays)
	}
	if delays[0] != defaultTMDBSourceSpacing {
		t.Fatalf("first delay = %s, want %s", delays[0], defaultTMDBSourceSpacing)
	}
	if delays[1] != defaultAniListSourceSpacing {
		t.Fatalf("second delay = %s, want %s", delays[1], defaultAniListSourceSpacing)
	}
}

func TestSourceCacheRefresherSkipsWhenLockAlreadyHeld(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	lockKey := sourceLockKey("locked-key")
	if err := redisClient.Set(ctx, lockKey, "busy", time.Minute).Err(); err != nil {
		t.Fatalf("seed lock key: %v", err)
	}

	called := false
	refresher := NewSourceCacheRefresher(redisClient, logging.New("test"), []SourceCacheSpec{{
		Name:     "locked",
		CacheKey: func() string { return "locked-key" },
		Refresh: func(context.Context) error {
			called = true
			return nil
		},
	}})

	refresher.RefreshAll(ctx)

	if called {
		t.Fatalf("expected refresh to be skipped while lock is held")
	}
}

func TestSourceCacheRefresherStartRefreshesOnInterval(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	var mu sync.Mutex
	calls := 0
	refresher := NewSourceCacheRefresher(redisClient, logging.New("test"), []SourceCacheSpec{{
		Name:     "interval",
		CacheKey: func() string { return "interval-key" },
		Refresh: func(context.Context) error {
			mu.Lock()
			defer mu.Unlock()
			calls++
			return nil
		},
	}})
	refresher.interval = 20 * time.Millisecond

	go refresher.Start(ctx)

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		current := calls
		mu.Unlock()
		if current >= 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Fatalf("expected at least one scheduled refresh")
}
