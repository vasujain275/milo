package discover

import (
	"context"
	"sync"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/vasujain275/milo/internal/logging"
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
