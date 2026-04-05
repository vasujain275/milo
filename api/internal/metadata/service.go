package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/redis/go-redis/v9"

	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/anilist"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/tmdb"
)

var ErrNotFound = errors.New("metadata not found")

type Service struct {
	redis   *redis.Client
	db      postgres.Querier
	tmdb    tmdb.TMDBClient
	anilist anilist.AniListClient
	logger  *logging.Logger
}

func NewService(
	redisClient *redis.Client,
	db postgres.Querier,
	tmdbClient tmdb.TMDBClient,
	anilistClient anilist.AniListClient,
	logger *logging.Logger,
) *Service {
	return &Service{
		redis:   redisClient,
		db:      db,
		tmdb:    tmdbClient,
		anilist: anilistClient,
		logger:  logger,
	}
}

// GetMetadata implements three-tier caching: Redis → PostgreSQL → Provider
func (s *Service) GetMetadata(ctx context.Context, provider, providerID string) (*TitleMetadata, error) {
	cacheKey := RedisKey(provider, providerID)

	// 1. Try Redis
	if data, err := s.getFromRedis(ctx, cacheKey); err == nil {
		s.logger.Debug("Cache hit (Redis)", "provider", provider, "id", providerID)
		return data, nil
	} else if !errors.Is(err, redis.Nil) {
		s.logger.Warn("Redis error, continuing to PG", "error", err)
	}

	// 2. Try PostgreSQL
	if data, err := s.getFromPostgres(ctx, provider, providerID); err == nil {
		s.logger.Debug("Cache hit (PostgreSQL)", "provider", provider, "id", providerID)
		// Warm Redis asynchronously
		go s.warmRedis(context.Background(), cacheKey, data)
		return data, nil
	}

	// 3. Fetch from Provider
	s.logger.Debug("Cache miss, fetching from provider", "provider", provider, "id", providerID)
	data, err := s.fetchFromProvider(ctx, provider, providerID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch from provider: %w", err)
	}

	// 4. Store in PostgreSQL (sync)
	if err := s.storeInPostgres(ctx, data); err != nil {
		s.logger.Error("Failed to store in PostgreSQL", "error", err)
	}

	// 5. Cache in Redis (async)
	go s.warmRedis(context.Background(), cacheKey, data)

	return data, nil
}

func (s *Service) getFromRedis(ctx context.Context, key string) (*TitleMetadata, error) {
	data, err := s.redis.Get(ctx, key).Bytes()
	if err != nil {
		return nil, err
	}

	var metadata TitleMetadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return nil, err
	}

	return &metadata, nil
}

func (s *Service) getFromPostgres(ctx context.Context, provider, providerID string) (*TitleMetadata, error) {
	cached, err := s.db.GetCachedMetadata(ctx, postgres.GetCachedMetadataParams{
		Provider:   provider,
		ProviderID: providerID,
	})
	if err != nil {
		return nil, err
	}

	var metadata TitleMetadata
	if err := json.Unmarshal(cached.Payload, &metadata); err != nil {
		return nil, err
	}

	return &metadata, nil
}

func (s *Service) fetchFromProvider(ctx context.Context, provider, providerID string) (*TitleMetadata, error) {
	switch provider {
	case "anilist":
		id, err := strconv.Atoi(providerID)
		if err != nil {
			return nil, fmt.Errorf("invalid AniList ID: %w", err)
		}
		media, err := s.anilist.GetAnimeByID(ctx, id)
		if err != nil {
			return nil, err
		}
		return MapAniListToMetadata(media), nil
	case "tmdb":
		// TMDB IDs are just integers, but we need to determine if it's a movie or TV show
		// Try movie first, then TV if that fails
		id, err := strconv.Atoi(providerID)
		if err != nil {
			return nil, fmt.Errorf("invalid TMDB ID: %w", err)
		}

		// Try as movie first
		movie, err := s.tmdb.GetMovieByID(ctx, id)
		if err == nil {
			return MapTMDBMovieDetailsToMetadata(movie), nil
		}

		// If movie fetch failed, try as TV show
		show, tvErr := s.tmdb.GetTVShowByID(ctx, id)
		if tvErr == nil {
			return MapTMDBTVShowDetailsToMetadata(show), nil
		}

		// Both failed
		return nil, fmt.Errorf("failed to fetch TMDB ID %s as movie or TV show: movie_err=%v, tv_err=%v", providerID, err, tvErr)
	default:
		return nil, fmt.Errorf("unknown provider: %s", provider)
	}
}

func (s *Service) storeInPostgres(ctx context.Context, metadata *TitleMetadata) error {
	payload, err := json.Marshal(metadata)
	if err != nil {
		return err
	}

	// Prepare next_airing_at as pgtype.Timestamptz
	var nextAiringAt pgtype.Timestamptz
	if metadata.NextAiring != nil {
		nextAiringAt = pgtype.Timestamptz{
			Time:  *metadata.NextAiring,
			Valid: true,
		}
	}

	_, err = s.db.UpsertCachedMetadata(ctx, postgres.UpsertCachedMetadataParams{
		Provider:     metadata.Provider,
		ProviderID:   metadata.ProviderID,
		TitleType:    metadata.TitleType,
		Payload:      payload,
		Status:       metadata.Status,
		NextAiringAt: nextAiringAt,
	})
	return err
}

func (s *Service) warmRedis(ctx context.Context, key string, metadata *TitleMetadata) {
	data, err := json.Marshal(metadata)
	if err != nil {
		s.logger.Error("Failed to marshal for Redis", "error", err)
		return
	}

	if err := s.redis.Set(ctx, key, data, MetadataTTL).Err(); err != nil {
		s.logger.Error("Failed to warm Redis cache", "error", err)
	}
}
