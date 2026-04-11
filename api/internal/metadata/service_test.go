package metadata

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/anilist"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/tmdb"
)

type stubQuerier struct {
	postgres.Querier
	getCachedMetadataFunc    func(ctx context.Context, arg postgres.GetCachedMetadataParams) (postgres.TitleMetadataCache, error)
	upsertCachedMetadataFunc func(ctx context.Context, arg postgres.UpsertCachedMetadataParams) (postgres.TitleMetadataCache, error)
}

func (s stubQuerier) GetCachedMetadata(ctx context.Context, arg postgres.GetCachedMetadataParams) (postgres.TitleMetadataCache, error) {
	return s.getCachedMetadataFunc(ctx, arg)
}

func (s stubQuerier) UpsertCachedMetadata(ctx context.Context, arg postgres.UpsertCachedMetadataParams) (postgres.TitleMetadataCache, error) {
	return s.upsertCachedMetadataFunc(ctx, arg)
}

type stubTMDBClient struct {
	tmdb.TMDBClient
	movieByIDCalls int
	movie          *tmdb.MovieDetails
}

func (s *stubTMDBClient) GetMovieByID(ctx context.Context, id int) (*tmdb.MovieDetails, error) {
	s.movieByIDCalls++
	return s.movie, nil
}

type stubAniListClient struct{ anilist.AniListClient }

func TestGetMetadataSyncWarmsRedisAfterProviderFetch(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	movie := &tmdb.MovieDetails{
		ID:          42,
		Title:       "Provider Movie",
		Overview:    "overview",
		ReleaseDate: "2024-02-03",
		Status:      "Released",
		VoteAverage: 7.4,
		Popularity:  123.4,
	}
	tmdbClient := &stubTMDBClient{movie: movie}
	db := stubQuerier{
		getCachedMetadataFunc: func(ctx context.Context, arg postgres.GetCachedMetadataParams) (postgres.TitleMetadataCache, error) {
			return postgres.TitleMetadataCache{}, redis.Nil
		},
		upsertCachedMetadataFunc: func(ctx context.Context, arg postgres.UpsertCachedMetadataParams) (postgres.TitleMetadataCache, error) {
			return postgres.TitleMetadataCache{}, nil
		},
	}

	service := NewService(redisClient, db, tmdbClient, &stubAniListClient{}, logging.New("test"))

	metadata, err := service.GetMetadata(ctx, "tmdb", "42", "movie")
	if err != nil {
		t.Fatalf("GetMetadata returned error: %v", err)
	}
	if tmdbClient.movieByIDCalls != 1 {
		t.Fatalf("expected one TMDB fetch, got %d", tmdbClient.movieByIDCalls)
	}

	cacheKey := RedisKey("tmdb", "42", "movie")
	cached, err := redisClient.Get(ctx, cacheKey).Bytes()
	if err != nil {
		t.Fatalf("expected redis key %q to exist before return: %v", cacheKey, err)
	}

	var cachedMetadata TitleMetadata
	if err := json.Unmarshal(cached, &cachedMetadata); err != nil {
		t.Fatalf("failed to unmarshal cached metadata: %v", err)
	}
	if cachedMetadata.ProviderID != metadata.ProviderID || cachedMetadata.Title != metadata.Title {
		t.Fatalf("cached metadata mismatch: got provider_id=%q title=%q", cachedMetadata.ProviderID, cachedMetadata.Title)
	}
}

func TestGetMetadataSyncWarmsRedisAfterPostgresHit(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })

	now := time.Now().UTC().Truncate(time.Second)
	expected := &TitleMetadata{
		Provider:   "tmdb",
		ProviderID: "99",
		TitleType:  "movie",
		Title:      "Cached Movie",
		Synopsis:   "cached",
		Status:     "released",
		FetchedAt:  now,
	}
	payload, err := json.Marshal(expected)
	if err != nil {
		t.Fatalf("marshal metadata: %v", err)
	}

	db := stubQuerier{
		getCachedMetadataFunc: func(ctx context.Context, arg postgres.GetCachedMetadataParams) (postgres.TitleMetadataCache, error) {
			return postgres.TitleMetadataCache{Payload: payload}, nil
		},
		upsertCachedMetadataFunc: func(ctx context.Context, arg postgres.UpsertCachedMetadataParams) (postgres.TitleMetadataCache, error) {
			t.Fatalf("unexpected postgres upsert on postgres cache hit")
			return postgres.TitleMetadataCache{}, nil
		},
	}

	service := NewService(redisClient, db, &stubTMDBClient{}, &stubAniListClient{}, logging.New("test"))

	metadata, err := service.GetMetadata(ctx, "tmdb", "99", "movie")
	if err != nil {
		t.Fatalf("GetMetadata returned error: %v", err)
	}
	if metadata.Title != expected.Title {
		t.Fatalf("expected title %q, got %q", expected.Title, metadata.Title)
	}

	cacheKey := RedisKey("tmdb", "99", "movie")
	cached, err := redisClient.Get(ctx, cacheKey).Bytes()
	if err != nil {
		t.Fatalf("expected redis key %q to exist before return: %v", cacheKey, err)
	}

	var cachedMetadata TitleMetadata
	if err := json.Unmarshal(cached, &cachedMetadata); err != nil {
		t.Fatalf("failed to unmarshal cached metadata: %v", err)
	}
	if cachedMetadata.Title != expected.Title {
		t.Fatalf("expected cached title %q, got %q", expected.Title, cachedMetadata.Title)
	}
}
