package providercache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/redis/go-redis/v9"

	"github.com/vasujain275/milo/internal/adapters/postgres"
)

const requestHashVersion = 1

type Provider string

type Operation string

const (
	ProviderTMDB    Provider = "tmdb"
	ProviderAniList Provider = "anilist"
)

type Request struct {
	Provider   Provider
	Operation  string
	Params     any
	TTL        time.Duration
	StaleTTL   *time.Duration
	StatusCode *int
}

type Cache interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
}

type GoRedisCache struct {
	client *redis.Client
}

func NewGoRedisCache(client *redis.Client) *GoRedisCache {
	return &GoRedisCache{client: client}
}

func (c *GoRedisCache) Get(ctx context.Context, key string) ([]byte, error) {
	return c.client.Get(ctx, key).Bytes()
}

func (c *GoRedisCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	return c.client.Set(ctx, key, value, ttl).Err()
}

type Store interface {
	GetFreshProviderAPICache(ctx context.Context, arg postgres.GetFreshProviderAPICacheParams) (postgres.ProviderApiCache, error)
	GetStaleProviderAPICache(ctx context.Context, arg postgres.GetStaleProviderAPICacheParams) (postgres.ProviderApiCache, error)
	UpsertProviderAPICache(ctx context.Context, arg postgres.UpsertProviderAPICacheParams) (postgres.ProviderApiCache, error)
	DeleteExpiredProviderAPICache(ctx context.Context) error
}

type Service struct {
	cache Cache
	store Store

	mu         sync.Mutex
	inflight   map[string]*inflightCall
	refreshing map[string]struct{}
}

type inflightCall struct {
	done     chan struct{}
	response json.RawMessage
	err      error
}

func NewService(cache Cache, store Store) *Service {
	return &Service{
		cache:      cache,
		store:      store,
		inflight:   make(map[string]*inflightCall),
		refreshing: make(map[string]struct{}),
	}
}

func (s *Service) GetOrFetch(ctx context.Context, req Request, fetch func(context.Context) (any, error)) (json.RawMessage, error) {
	hash, err := RequestHash(req)
	if err != nil {
		return nil, err
	}

	key := RedisKey(req.Provider, req.Operation, hash)

	if cached, err := s.cache.Get(ctx, key); err == nil {
		return json.RawMessage(cached), nil
	} else if !errors.Is(err, redis.Nil) {
		// Cache errors are soft; continue to PostgreSQL.
	}

	return s.doInflight(key, func() (json.RawMessage, error) {
		fresh, err := s.store.GetFreshProviderAPICache(ctx, postgres.GetFreshProviderAPICacheParams{
			Provider:    string(req.Provider),
			Operation:   req.Operation,
			RequestHash: hash,
		})
		if err == nil {
			_ = s.cache.Set(ctx, key, fresh.Response, req.TTL)
			return json.RawMessage(fresh.Response), nil
		}

		stale, staleErr := s.store.GetStaleProviderAPICache(ctx, postgres.GetStaleProviderAPICacheParams{
			Provider:    string(req.Provider),
			Operation:   req.Operation,
			RequestHash: hash,
		})
		if staleErr == nil && len(stale.Response) > 0 {
			s.cacheStaleResponse(ctx, key, stale)
			s.startRefresh(key, func() {
				value, err := fetch(context.Background())
				if err != nil {
					return
				}
				_, _ = s.persistFetchedValue(context.Background(), req, hash, key, value)
			})
			return json.RawMessage(stale.Response), nil
		}

		value, fetchErr := fetch(ctx)
		if fetchErr != nil {
			if stale, staleErr := s.store.GetStaleProviderAPICache(ctx, postgres.GetStaleProviderAPICacheParams{
				Provider:    string(req.Provider),
				Operation:   req.Operation,
				RequestHash: hash,
			}); staleErr == nil && len(stale.Response) > 0 {
				s.cacheStaleResponse(ctx, key, stale)
				return json.RawMessage(stale.Response), nil
			}
			return nil, fetchErr
		}

		return s.persistFetchedValue(ctx, req, hash, key, value)
	})
}

func (s *Service) doInflight(key string, fn func() (json.RawMessage, error)) (json.RawMessage, error) {
	s.mu.Lock()
	if call, ok := s.inflight[key]; ok {
		s.mu.Unlock()
		<-call.done
		return call.response, call.err
	}

	call := &inflightCall{done: make(chan struct{})}
	s.inflight[key] = call
	s.mu.Unlock()

	defer func() {
		close(call.done)
		s.mu.Lock()
		delete(s.inflight, key)
		s.mu.Unlock()
	}()

	call.response, call.err = fn()
	return call.response, call.err
}

func (s *Service) startRefresh(key string, fn func()) {
	s.mu.Lock()
	if _, ok := s.refreshing[key]; ok {
		s.mu.Unlock()
		return
	}
	s.refreshing[key] = struct{}{}
	s.mu.Unlock()

	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.refreshing, key)
			s.mu.Unlock()
		}()
		fn()
	}()
}

func (s *Service) cacheStaleResponse(ctx context.Context, key string, stale postgres.ProviderApiCache) {
	if staleUntil, ok := timeFromTimestamptz(stale.StaleUntil); ok {
		remaining := time.Until(staleUntil)
		if remaining > 0 {
			_ = s.cache.Set(ctx, key, stale.Response, remaining)
		}
	}
}

func (s *Service) persistFetchedValue(ctx context.Context, req Request, hash, key string, value any) (json.RawMessage, error) {
	requestBody, err := canonicalRequestPayload(req)
	if err != nil {
		return nil, err
	}

	response, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}

	expiresAt := pgtype.Timestamptz{Time: time.Now().UTC().Add(req.TTL), Valid: true}
	var staleUntil pgtype.Timestamptz
	if req.StaleTTL != nil {
		staleUntil = pgtype.Timestamptz{Time: expiresAt.Time.Add(*req.StaleTTL), Valid: true}
	}

	statusCode := pgtype.Int4{}
	if req.StatusCode != nil {
		statusCode = pgtype.Int4{Int32: int32(*req.StatusCode), Valid: true}
	}

	if _, err := s.store.UpsertProviderAPICache(ctx, postgres.UpsertProviderAPICacheParams{
		Provider:    string(req.Provider),
		Operation:   req.Operation,
		RequestHash: hash,
		Request:     requestBody,
		Response:    response,
		StatusCode:  statusCode,
		ExpiresAt:   expiresAt,
		StaleUntil:  staleUntil,
	}); err != nil {
		// Best-effort cache write; return the fetched payload.
	}

	_ = s.cache.Set(ctx, key, response, req.TTL)
	return json.RawMessage(response), nil
}

func RequestHash(req Request) (string, error) {
	data, err := canonicalRequestPayload(req)
	if err != nil {
		return "", err
	}

	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func RedisKey(provider Provider, operation, hash string) string {
	return fmt.Sprintf("provider_api:v1:%s:%s:%s", provider, operation, hash)
}

func canonicalRequestPayload(req Request) ([]byte, error) {
	payload := struct {
		Version   int    `json:"version"`
		Provider  string `json:"provider"`
		Operation string `json:"operation"`
		Params    any    `json:"params"`
	}{
		Version:   requestHashVersion,
		Provider:  string(req.Provider),
		Operation: req.Operation,
		Params:    req.Params,
	}

	return json.Marshal(payload)
}

func timeFromTimestamptz(ts pgtype.Timestamptz) (time.Time, bool) {
	if !ts.Valid {
		return time.Time{}, false
	}
	return ts.Time, true
}
