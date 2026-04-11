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
var ErrInvalidProvider = errors.New("invalid metadata provider")
var ErrInvalidTitleType = errors.New("invalid metadata title type")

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

// GetMetadata implements three-tier caching: Redis -> PostgreSQL -> Provider.
func (s *Service) GetMetadata(ctx context.Context, provider, providerID, titleType string) (*TitleMetadata, error) {
	if provider == "tmdb" && titleType == "" {
		return s.getTMDBMetadataWithoutType(ctx, providerID)
	}

	normalizedTitleType, err := normalizeTitleType(provider, titleType)
	if err != nil {
		return nil, err
	}

	return s.getMetadataForTitleType(ctx, provider, providerID, normalizedTitleType)
}

func (s *Service) getMetadataForTitleType(ctx context.Context, provider, providerID, titleType string) (*TitleMetadata, error) {

	cacheKey := RedisKey(provider, providerID, titleType)

	// 1. Try Redis
	if data, err := s.getFromRedis(ctx, cacheKey); err == nil {
		s.logger.Debug("Cache hit (Redis)", "provider", provider, "id", providerID)
		return data, nil
	} else if !errors.Is(err, redis.Nil) {
		s.logger.Warn("Redis error, continuing to PG", "error", err)
	}

	// 2. Try PostgreSQL
	if data, err := s.getFromPostgres(ctx, provider, providerID, titleType); err == nil {
		s.logger.Debug("Cache hit (PostgreSQL)", "provider", provider, "id", providerID)
		// Warm Redis synchronously so cache state is deterministic before return.
		s.warmRedis(ctx, cacheKey, data)
		return data, nil
	}

	// 3. Fetch from Provider
	s.logger.Debug("Cache miss, fetching from provider", "provider", provider, "id", providerID, "title_type", titleType)
	data, err := s.fetchFromProvider(ctx, provider, providerID, titleType)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch from provider: %w", err)
	}

	// 4. Store in PostgreSQL (sync)
	if err := s.storeInPostgres(ctx, data); err != nil {
		s.logger.Error("Failed to store in PostgreSQL", "error", err)
	}

	// 5. Cache in Redis synchronously so refresh callers observe fully warmed metadata.
	s.warmRedis(ctx, cacheKey, data)

	return data, nil
}

func (s *Service) getTMDBMetadataWithoutType(ctx context.Context, providerID string) (*TitleMetadata, error) {
	lastErr := error(ErrNotFound)

	for _, titleType := range []string{"movie", "tv"} {
		data, err := s.getMetadataForTitleType(ctx, "tmdb", providerID, titleType)
		if err == nil {
			return data, nil
		}
		lastErr = err
	}

	return nil, lastErr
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

func (s *Service) getFromPostgres(ctx context.Context, provider, providerID, titleType string) (*TitleMetadata, error) {
	cached, err := s.db.GetCachedMetadata(ctx, postgres.GetCachedMetadataParams{
		Provider:   provider,
		ProviderID: providerID,
		TitleType:  titleType,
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

func (s *Service) fetchFromProvider(ctx context.Context, provider, providerID, titleType string) (*TitleMetadata, error) {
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
		id, err := strconv.Atoi(providerID)
		if err != nil {
			return nil, fmt.Errorf("invalid TMDB ID: %w", err)
		}

		switch titleType {
		case "movie":
			movie, err := s.tmdb.GetMovieByID(ctx, id)
			if err != nil {
				return nil, err
			}
			return MapTMDBMovieDetailsToMetadata(movie), nil
		case "tv":
			show, err := s.tmdb.GetTVShowByID(ctx, id)
			if err != nil {
				return nil, err
			}
			return MapTMDBTVShowDetailsToMetadata(show), nil
		default:
			return nil, ErrInvalidTitleType
		}
	default:
		return nil, ErrInvalidProvider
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

func normalizeTitleType(provider, titleType string) (string, error) {
	switch provider {
	case "anilist":
		if titleType == "" || titleType == "anime" {
			return "anime", nil
		}
		return "", ErrInvalidTitleType
	case "tmdb":
		switch titleType {
		case "movie":
			return "movie", nil
		case "tv", "series", "tv_show":
			return "tv", nil
		default:
			return "", ErrInvalidTitleType
		}
	default:
		return "", ErrInvalidProvider
	}
}
