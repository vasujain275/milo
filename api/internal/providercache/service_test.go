package providercache

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/vasujain275/milo/internal/adapters/postgres"
)

type fakeCache struct {
	mu   sync.Mutex
	data map[string][]byte
}

func newFakeCache() *fakeCache {
	return &fakeCache{data: make(map[string][]byte)}
}

func (f *fakeCache) Get(_ context.Context, key string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	value, ok := f.data[key]
	if !ok {
		return nil, redisNil
	}
	return append([]byte(nil), value...), nil
}

func (f *fakeCache) Set(_ context.Context, key string, value []byte, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.data[key] = append([]byte(nil), value...)
	return nil
}

func (f *fakeCache) has(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.data[key]
	return ok
}

type fakeStore struct {
	freshFunc          func(context.Context, postgres.GetFreshProviderAPICacheParams) (postgres.ProviderApiCache, error)
	staleFunc          func(context.Context, postgres.GetStaleProviderAPICacheParams) (postgres.ProviderApiCache, error)
	upsertFunc         func(context.Context, postgres.UpsertProviderAPICacheParams) (postgres.ProviderApiCache, error)
	deleteExpiredCalls int
}

func (f *fakeStore) GetFreshProviderAPICache(ctx context.Context, arg postgres.GetFreshProviderAPICacheParams) (postgres.ProviderApiCache, error) {
	return f.freshFunc(ctx, arg)
}

func (f *fakeStore) GetStaleProviderAPICache(ctx context.Context, arg postgres.GetStaleProviderAPICacheParams) (postgres.ProviderApiCache, error) {
	return f.staleFunc(ctx, arg)
}

func (f *fakeStore) UpsertProviderAPICache(ctx context.Context, arg postgres.UpsertProviderAPICacheParams) (postgres.ProviderApiCache, error) {
	return f.upsertFunc(ctx, arg)
}

func (f *fakeStore) DeleteExpiredProviderAPICache(context.Context) error {
	f.deleteExpiredCalls++
	return nil
}

var redisNil = errors.New("redis: nil")

func TestGetOrFetchRedisHitSkipsPostgresAndFetch(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cache := newFakeCache()
	store := &fakeStore{
		freshFunc: func(context.Context, postgres.GetFreshProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			t.Fatalf("unexpected postgres fresh lookup")
			return postgres.ProviderApiCache{}, nil
		},
		staleFunc: func(context.Context, postgres.GetStaleProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			t.Fatalf("unexpected postgres stale lookup")
			return postgres.ProviderApiCache{}, nil
		},
		upsertFunc: func(context.Context, postgres.UpsertProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			t.Fatalf("unexpected postgres upsert")
			return postgres.ProviderApiCache{}, nil
		},
	}

	service := NewService(cache, store)
	req := Request{Provider: ProviderTMDB, Operation: "search", Params: map[string]any{"q": "naruto"}, TTL: time.Hour}
	hash, err := RequestHash(req)
	if err != nil {
		t.Fatalf("RequestHash: %v", err)
	}
	key := RedisKey(req.Provider, req.Operation, hash)
	if err := cache.Set(ctx, key, []byte(`{"ok":true}`), time.Hour); err != nil {
		t.Fatalf("seed redis: %v", err)
	}

	resp, err := service.GetOrFetch(ctx, req, func(context.Context) (any, error) {
		t.Fatalf("unexpected fetch")
		return nil, nil
	})
	if err != nil {
		t.Fatalf("GetOrFetch: %v", err)
	}
	if string(resp) != `{"ok":true}` {
		t.Fatalf("unexpected response: %s", string(resp))
	}
}

func TestGetOrFetchPostgresHitWarmsRedis(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cache := newFakeCache()
	expected := []byte(`{"title":"cached"}`)
	store := &fakeStore{
		freshFunc: func(context.Context, postgres.GetFreshProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{Response: expected}, nil
		},
		staleFunc: func(context.Context, postgres.GetStaleProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			t.Fatalf("unexpected postgres stale lookup")
			return postgres.ProviderApiCache{}, nil
		},
		upsertFunc: func(context.Context, postgres.UpsertProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			t.Fatalf("unexpected postgres upsert")
			return postgres.ProviderApiCache{}, nil
		},
	}

	service := NewService(cache, store)
	req := Request{Provider: ProviderAniList, Operation: "animeById", Params: map[string]any{"id": 1}, TTL: time.Hour}

	resp, err := service.GetOrFetch(ctx, req, func(context.Context) (any, error) {
		t.Fatalf("unexpected fetch")
		return nil, nil
	})
	if err != nil {
		t.Fatalf("GetOrFetch: %v", err)
	}
	if string(resp) != string(expected) {
		t.Fatalf("unexpected response: %s", string(resp))
	}

	hash, err := RequestHash(req)
	if err != nil {
		t.Fatalf("RequestHash: %v", err)
	}
	if !cache.has(RedisKey(req.Provider, req.Operation, hash)) {
		t.Fatalf("expected redis to be warmed")
	}
}

func TestGetOrFetchMissFetchesUpsertsAndSetsRedis(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cache := newFakeCache()
	var upsertArg postgres.UpsertProviderAPICacheParams
	store := &fakeStore{
		freshFunc: func(context.Context, postgres.GetFreshProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, redisNil
		},
		staleFunc: func(context.Context, postgres.GetStaleProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, redisNil
		},
		upsertFunc: func(_ context.Context, arg postgres.UpsertProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			upsertArg = arg
			return postgres.ProviderApiCache{}, nil
		},
	}

	service := NewService(cache, store)
	req := Request{Provider: ProviderTMDB, Operation: "popular", Params: map[string]any{"page": 1}, TTL: time.Minute}
	resp, err := service.GetOrFetch(ctx, req, func(context.Context) (any, error) {
		return map[string]any{"results": []string{"a"}}, nil
	})
	if err != nil {
		t.Fatalf("GetOrFetch: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(resp, &decoded); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if _, ok := decoded["results"]; !ok {
		t.Fatalf("expected response results, got %v", decoded)
	}

	if string(upsertArg.Provider) != string(ProviderTMDB) || upsertArg.Operation != req.Operation {
		t.Fatalf("unexpected upsert arg: %+v", upsertArg)
	}
	if len(upsertArg.Response) == 0 || len(upsertArg.Request) == 0 {
		t.Fatalf("expected request and response payloads to be stored")
	}

	hash, err := RequestHash(req)
	if err != nil {
		t.Fatalf("RequestHash: %v", err)
	}
	cached, err := cache.Get(ctx, RedisKey(req.Provider, req.Operation, hash))
	if err != nil {
		t.Fatalf("expected redis cache: %v", err)
	}
	if string(cached) != string(resp) {
		t.Fatalf("redis cache mismatch")
	}
}

func TestGetOrFetchReturnsStaleImmediatelyOnFreshMiss(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cache := newFakeCache()
	staleUntil := pgtype.Timestamptz{Time: time.Now().UTC().Add(time.Hour), Valid: true}
	stalePayload := []byte(`{"stale":true}`)
	var fetchCalls int32
	started := make(chan struct{})
	var startedOnce sync.Once
	release := make(chan struct{})
	store := &fakeStore{
		freshFunc: func(context.Context, postgres.GetFreshProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, redisNil
		},
		staleFunc: func(context.Context, postgres.GetStaleProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{Response: stalePayload, StaleUntil: staleUntil}, nil
		},
		upsertFunc: func(context.Context, postgres.UpsertProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, nil
		},
	}

	service := NewService(cache, store)
	req := Request{Provider: ProviderTMDB, Operation: "detail", Params: map[string]any{"id": 7}, TTL: time.Minute}
	done := make(chan struct{})
	var resp json.RawMessage
	var err error
	go func() {
		defer close(done)
		resp, err = service.GetOrFetch(ctx, req, func(context.Context) (any, error) {
			if atomic.AddInt32(&fetchCalls, 1) != 1 {
				t.Errorf("unexpected extra fetch")
			}
			startedOnce.Do(func() { close(started) })
			<-release
			return map[string]any{"fresh": true}, nil
		})
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("GetOrFetch blocked on background refresh")
	}
	if err != nil {
		t.Fatalf("GetOrFetch: %v", err)
	}
	if string(resp) != string(stalePayload) {
		t.Fatalf("unexpected stale payload: %s", string(resp))
	}

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatalf("expected background refresh to start")
	}
	close(release)
}

func TestGetOrFetchDedupesStaleRefreshByKey(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cache := newFakeCache()
	staleUntil := pgtype.Timestamptz{Time: time.Now().UTC().Add(time.Hour), Valid: true}
	stalePayload := []byte(`{"stale":true}`)
	var fetchCalls int32
	started := make(chan struct{})
	var startedOnce sync.Once
	release := make(chan struct{})
	store := &fakeStore{
		freshFunc: func(context.Context, postgres.GetFreshProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, redisNil
		},
		staleFunc: func(context.Context, postgres.GetStaleProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{Response: stalePayload, StaleUntil: staleUntil}, nil
		},
		upsertFunc: func(context.Context, postgres.UpsertProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, nil
		},
	}

	service := NewService(cache, store)
	req := Request{Provider: ProviderTMDB, Operation: "detail", Params: map[string]any{"id": 7}, TTL: time.Minute}
	fetch := func(context.Context) (any, error) {
		if atomic.AddInt32(&fetchCalls, 1) != 1 {
			t.Errorf("unexpected extra fetch")
		}
		startedOnce.Do(func() { close(started) })
		<-release
		return map[string]any{"fresh": true}, nil
	}

	resp, err := service.GetOrFetch(ctx, req, fetch)
	if err != nil {
		t.Fatalf("GetOrFetch first: %v", err)
	}
	if string(resp) != string(stalePayload) {
		t.Fatalf("unexpected stale payload: %s", string(resp))
	}

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatalf("expected background refresh to start")
	}

	resp, err = service.GetOrFetch(ctx, req, fetch)
	if err != nil {
		t.Fatalf("GetOrFetch second: %v", err)
	}
	if string(resp) != string(stalePayload) {
		t.Fatalf("unexpected stale payload on second hit: %s", string(resp))
	}

	if got := atomic.LoadInt32(&fetchCalls); got != 1 {
		t.Fatalf("expected one background refresh, got %d", got)
	}
	close(release)
}

func TestGetOrFetchReturnsStaleWhenFetchFails(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cache := newFakeCache()
	staleUntil := pgtype.Timestamptz{Time: time.Now().UTC().Add(time.Hour), Valid: true}
	stalePayload := []byte(`{"stale":true}`)
	var staleLookups int32
	store := &fakeStore{
		freshFunc: func(context.Context, postgres.GetFreshProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, redisNil
		},
		staleFunc: func(context.Context, postgres.GetStaleProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			if atomic.AddInt32(&staleLookups, 1) == 1 {
				return postgres.ProviderApiCache{}, redisNil
			}
			return postgres.ProviderApiCache{Response: stalePayload, StaleUntil: staleUntil}, nil
		},
		upsertFunc: func(context.Context, postgres.UpsertProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			t.Fatalf("unexpected upsert")
			return postgres.ProviderApiCache{}, nil
		},
	}

	service := NewService(cache, store)
	req := Request{Provider: ProviderTMDB, Operation: "detail", Params: map[string]any{"id": 7}, TTL: time.Minute}
	resp, err := service.GetOrFetch(ctx, req, func(context.Context) (any, error) {
		return nil, errors.New("provider failed")
	})
	if err != nil {
		t.Fatalf("expected stale fallback, got error: %v", err)
	}
	if string(resp) != string(stalePayload) {
		t.Fatalf("unexpected stale payload: %s", string(resp))
	}
	if got := atomic.LoadInt32(&staleLookups); got != 2 {
		t.Fatalf("expected fallback stale lookup, got %d lookups", got)
	}
}

func TestGetOrFetchReturnsErrorWithoutStale(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cache := newFakeCache()
	store := &fakeStore{
		freshFunc: func(context.Context, postgres.GetFreshProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, redisNil
		},
		staleFunc: func(context.Context, postgres.GetStaleProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, redisNil
		},
		upsertFunc: func(context.Context, postgres.UpsertProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			t.Fatalf("unexpected upsert")
			return postgres.ProviderApiCache{}, nil
		},
	}

	service := NewService(cache, store)
	req := Request{Provider: ProviderAniList, Operation: "detail", Params: map[string]any{"id": 9}, TTL: time.Minute}
	_, err := service.GetOrFetch(ctx, req, func(context.Context) (any, error) {
		return nil, errors.New("provider failed")
	})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestGetOrFetchCoalescesSameKeyMisses(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cache := newFakeCache()
	store := &fakeStore{
		freshFunc: func(context.Context, postgres.GetFreshProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, redisNil
		},
		staleFunc: func(context.Context, postgres.GetStaleProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, redisNil
		},
		upsertFunc: func(context.Context, postgres.UpsertProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, nil
		},
	}

	service := NewService(cache, store)
	req := Request{Provider: ProviderTMDB, Operation: "coalesce", Params: map[string]any{"id": 1}, TTL: time.Minute}

	var fetchCalls int32
	started := make(chan struct{})
	var startedOnce sync.Once
	release := make(chan struct{})
	fetch := func(context.Context) (any, error) {
		if atomic.AddInt32(&fetchCalls, 1) != 1 {
			t.Errorf("unexpected extra fetch")
		}
		startedOnce.Do(func() { close(started) })
		<-release
		return map[string]any{"results": []string{"a"}}, nil
	}

	results := make(chan string, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	call := func() {
		defer wg.Done()
		resp, err := service.GetOrFetch(ctx, req, fetch)
		if err != nil {
			errs <- err
			return
		}
		results <- string(resp)
	}

	wg.Add(1)
	go call()
	<-started
	wg.Add(1)
	go call()
	time.Sleep(20 * time.Millisecond)
	if got := atomic.LoadInt32(&fetchCalls); got != 1 {
		t.Fatalf("expected one fetch, got %d", got)
	}
	close(release)
	wg.Wait()
	close(results)
	close(errs)

	if got := len(errs); got != 0 {
		t.Fatalf("unexpected errors: %d", got)
	}
	if got := len(results); got != 2 {
		t.Fatalf("expected 2 results, got %d", got)
	}
	first := <-results
	second := <-results
	if first != second {
		t.Fatalf("expected shared response, got %q and %q", first, second)
	}
}

func TestGetOrFetchSharesErrorForSameKeyMisses(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cache := newFakeCache()
	store := &fakeStore{
		freshFunc: func(context.Context, postgres.GetFreshProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, redisNil
		},
		staleFunc: func(context.Context, postgres.GetStaleProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, redisNil
		},
		upsertFunc: func(context.Context, postgres.UpsertProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, nil
		},
	}

	service := NewService(cache, store)
	req := Request{Provider: ProviderTMDB, Operation: "error", Params: map[string]any{"id": 2}, TTL: time.Minute}

	var fetchCalls int32
	started := make(chan struct{})
	var startedOnce sync.Once
	release := make(chan struct{})
	expectedErr := errors.New("provider failed")
	fetch := func(context.Context) (any, error) {
		if atomic.AddInt32(&fetchCalls, 1) != 1 {
			t.Errorf("unexpected extra fetch")
		}
		startedOnce.Do(func() { close(started) })
		<-release
		return nil, expectedErr
	}

	errs := make(chan error, 2)
	var wg sync.WaitGroup
	call := func() {
		defer wg.Done()
		_, err := service.GetOrFetch(ctx, req, fetch)
		errs <- err
	}

	wg.Add(1)
	go call()
	<-started
	wg.Add(1)
	go call()
	time.Sleep(20 * time.Millisecond)
	if got := atomic.LoadInt32(&fetchCalls); got != 1 {
		t.Fatalf("expected one fetch, got %d", got)
	}
	close(release)
	wg.Wait()
	close(errs)

	first := <-errs
	second := <-errs
	if first == nil || second == nil {
		t.Fatalf("expected errors, got %v and %v", first, second)
	}
	if first.Error() != expectedErr.Error() || second.Error() != expectedErr.Error() {
		t.Fatalf("unexpected errors: %v and %v", first, second)
	}
}

func TestGetOrFetchDifferentKeysDoNotCoalesce(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cache := newFakeCache()
	store := &fakeStore{
		freshFunc: func(context.Context, postgres.GetFreshProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, redisNil
		},
		staleFunc: func(context.Context, postgres.GetStaleProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, redisNil
		},
		upsertFunc: func(context.Context, postgres.UpsertProviderAPICacheParams) (postgres.ProviderApiCache, error) {
			return postgres.ProviderApiCache{}, nil
		},
	}

	service := NewService(cache, store)
	req1 := Request{Provider: ProviderTMDB, Operation: "one", Params: map[string]any{"id": 1}, TTL: time.Minute}
	req2 := Request{Provider: ProviderTMDB, Operation: "two", Params: map[string]any{"id": 2}, TTL: time.Minute}

	var fetchCalls int32
	firstStarted := make(chan struct{})
	var firstStartedOnce sync.Once
	secondStarted := make(chan struct{})
	var secondStartedOnce sync.Once
	releaseFirst := make(chan struct{})
	releaseSecond := make(chan struct{})
	fetch := func(context.Context) (any, error) {
		n := atomic.AddInt32(&fetchCalls, 1)
		if n == 1 {
			firstStartedOnce.Do(func() { close(firstStarted) })
			<-releaseFirst
			return map[string]any{"key": "one"}, nil
		}
		if n == 2 {
			secondStartedOnce.Do(func() { close(secondStarted) })
			<-releaseSecond
			return map[string]any{"key": "two"}, nil
		}
		t.Errorf("unexpected fetch call %d", n)
		return nil, errors.New("unexpected fetch call")
	}

	errs := make(chan error, 2)
	var wg sync.WaitGroup
	call := func(req Request) {
		defer wg.Done()
		_, err := service.GetOrFetch(ctx, req, fetch)
		errs <- err
	}

	wg.Add(1)
	go call(req1)
	<-firstStarted
	wg.Add(1)
	go call(req2)
	select {
	case <-secondStarted:
	case <-time.After(2 * time.Second):
		t.Fatalf("expected different key fetch to start independently")
	}
	close(releaseFirst)
	close(releaseSecond)
	wg.Wait()
	close(errs)

	if got := atomic.LoadInt32(&fetchCalls); got != 2 {
		t.Fatalf("expected two fetches, got %d", got)
	}
	for err := range errs {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

func TestRequestHashStableAcrossMapOrdering(t *testing.T) {
	t.Parallel()

	left, err := RequestHash(Request{Provider: ProviderTMDB, Operation: "search", Params: map[string]any{"b": 2, "a": 1}})
	if err != nil {
		t.Fatalf("RequestHash left: %v", err)
	}
	right, err := RequestHash(Request{Provider: ProviderTMDB, Operation: "search", Params: map[string]any{"a": 1, "b": 2}})
	if err != nil {
		t.Fatalf("RequestHash right: %v", err)
	}
	if left != right {
		t.Fatalf("expected stable hash, got %q and %q", left, right)
	}
}
