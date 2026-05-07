package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"

	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/adapters/postgres/migrations"
	"github.com/vasujain275/milo/internal/agent"
	"github.com/vasujain275/milo/internal/anilist"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/chat"
	"github.com/vasujain275/milo/internal/crypto"
	"github.com/vasujain275/milo/internal/discover"
	"github.com/vasujain275/milo/internal/entities"
	"github.com/vasujain275/milo/internal/env"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/memory"
	"github.com/vasujain275/milo/internal/metadata"
	"github.com/vasujain275/milo/internal/onboarding"
	"github.com/vasujain275/milo/internal/profile"
	"github.com/vasujain275/milo/internal/providercache"
	"github.com/vasujain275/milo/internal/providers"
	"github.com/vasujain275/milo/internal/recommendation"
	"github.com/vasujain275/milo/internal/stream"
	"github.com/vasujain275/milo/internal/tmdb"
	"github.com/vasujain275/milo/internal/watchhistory"
	"github.com/vasujain275/milo/internal/watchlist"
	"github.com/vasujain275/milo/internal/websearch"
)

// entitiesAdapter adapts the entities.Service to watchhistory.EntitiesService
type entitiesAdapter struct {
	svc entities.Service
}

func (a *entitiesAdapter) GetTitleByID(ctx context.Context, titleID uuid.UUID) (*watchhistory.TitleInfo, error) {
	title, err := a.svc.GetTitleByID(ctx, titleID)
	if err != nil {
		return nil, err
	}

	id, err := uuid.Parse(title.ID)
	if err != nil {
		return nil, fmt.Errorf("invalid title ID: %w", err)
	}

	return &watchhistory.TitleInfo{
		ID:            id,
		CanonicalName: title.CanonicalName,
		TitleType:     title.TitleType,
		PosterURL:     title.PosterURL,
	}, nil
}

func main() {
	// Load .env file
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using environment variables")
	}

	// Check for subcommands
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "migrate":
			runMigrations()
			return
		}
	}

	// Initialize logger
	logger := logging.New(env.GetString("ENV", "development"))
	defer logger.Sync()

	// Connect to PostgreSQL
	ctx := context.Background()
	databaseURL := env.GetString("DATABASE_URL", "")
	if databaseURL == "" {
		logger.Fatal("DATABASE_URL is required")
	}
	if env.GetBool("AUTO_MIGRATE", false) {
		runStartupMigrations(databaseURL, logger)
	}
	dbPool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		logger.Fatal("Failed to connect to database", "error", err)
	}
	defer dbPool.Close()

	// Verify database connection
	if err := dbPool.Ping(ctx); err != nil {
		logger.Fatal("Failed to ping database", "error", err)
	}
	logger.Info("Connected to PostgreSQL")

	// Connect to Redis
	redisOpts, err := redis.ParseURL(env.GetString("REDIS_URL", "redis://localhost:6379"))
	if err != nil {
		logger.Fatal("Failed to parse Redis URL", "error", err)
	}
	redisClient := redis.NewClient(redisOpts)
	defer redisClient.Close()

	// Verify Redis connection
	if err := redisClient.Ping(ctx).Err(); err != nil {
		logger.Fatal("Failed to ping Redis", "error", err)
	}
	logger.Info("Connected to Redis")

	// Initialize SQLC queries
	queries := postgres.New(dbPool)

	// Initialize Google OAuth verifier
	googleClientID := env.GetString("GOOGLE_CLIENT_ID", "")
	if googleClientID == "" {
		logger.Fatal("GOOGLE_CLIENT_ID is required")
	}
	googleVerifier, err := auth.NewGoogleVerifier(ctx, googleClientID)
	if err != nil {
		logger.Fatal("Failed to create Google verifier", "error", err)
	}
	logger.Info("Google OAuth verifier initialized")

	// Initialize JWT manager
	jwtSecret := env.GetString("JWT_SECRET", "")
	if jwtSecret == "" || len(jwtSecret) < 32 {
		logger.Fatal("JWT_SECRET must be at least 32 characters")
	}
	jwtManager := auth.NewJWTManager(jwtSecret)

	// Initialize auth service and handler
	authService := auth.NewService(queries, jwtManager, googleVerifier)
	authHandler := auth.NewHandler(authService)
	authMiddleware := auth.NewMiddleware(jwtManager, queries)

	// Initialize token encryptor for provider tokens
	tokenEncryptKey := env.GetString("TOKEN_ENCRYPT_KEY", "")
	if tokenEncryptKey == "" || len(tokenEncryptKey) < 32 {
		logger.Fatal("TOKEN_ENCRYPT_KEY must be at least 32 characters")
	}
	tokenEncryptor, err := crypto.NewTokenEncryptor(tokenEncryptKey)
	if err != nil {
		logger.Fatal("Failed to create token encryptor", "error", err)
	}

	// Initialize provider OAuth configs
	providerConfigs := map[string]providers.ProviderConfig{
		providers.ProviderAniList: {
			ClientID:     env.GetString("ANILIST_CLIENT_ID", ""),
			ClientSecret: env.GetString("ANILIST_CLIENT_SECRET", ""),
			RedirectURI:  env.GetString("ANILIST_REDIRECT_URI", ""),
			Scopes:       []string{},
		},
		providers.ProviderTrakt: {
			ClientID:     env.GetString("TRAKT_CLIENT_ID", ""),
			ClientSecret: env.GetString("TRAKT_CLIENT_SECRET", ""),
			RedirectURI:  env.GetString("TRAKT_REDIRECT_URI", ""),
			Scopes:       []string{},
		},
	}

	// Initialize provider service and handler
	providerService := providers.NewService(queries, tokenEncryptor, providerConfigs)
	providerHandler := providers.NewHandler(providerService)

	// Stream producer (NoOp for now - real Redis Streams implementation is POST-MVP)
	streamProducer := stream.NewNoopProducer()

	// Initialize provider cache service shared by TMDB and AniList
	providerCache := providercache.NewService(providercache.NewGoRedisCache(redisClient), queries)

	// Memory service used by chat/profile/onboarding surfaces
	memoryService := memory.NewService(queries, dbPool, nil)

	// Initialize TMDB client with caching
	tmdbAPIKey := env.GetString("TMDB_API_KEY", "")
	tmdbClient := tmdb.NewClient(tmdbAPIKey, logger)
	cachedTMDBClient := tmdb.NewCachedClient(tmdbClient, providerCache, logger)

	// Initialize AniList client
	anilistClient := anilist.NewClient(logger)
	cachedAniListClient := anilist.NewCachedClient(anilistClient, providerCache, logger)

	sourceRefresher := discover.NewSourceCacheRefresher(redisClient, logger, []discover.SourceCacheSpec{
		{
			Name:     "tmdb_movie_action",
			CacheKey: func() string { return tmdb.KeyDiscoverMovie(28) },
			Refresh: func(ctx context.Context) error {
				_, err := cachedTMDBClient.GetPopularMoviesByGenre(ctx, 28)
				return err
			},
		},
		{
			Name:     "tmdb_movie_comedy",
			CacheKey: func() string { return tmdb.KeyDiscoverMovie(35) },
			Refresh: func(ctx context.Context) error {
				_, err := cachedTMDBClient.GetPopularMoviesByGenre(ctx, 35)
				return err
			},
		},
		{
			Name:     "tmdb_movie_drama",
			CacheKey: func() string { return tmdb.KeyDiscoverMovie(18) },
			Refresh: func(ctx context.Context) error {
				_, err := cachedTMDBClient.GetPopularMoviesByGenre(ctx, 18)
				return err
			},
		},
		{
			Name:     "tmdb_movie_horror",
			CacheKey: func() string { return tmdb.KeyDiscoverMovie(27) },
			Refresh: func(ctx context.Context) error {
				_, err := cachedTMDBClient.GetPopularMoviesByGenre(ctx, 27)
				return err
			},
		},
		{
			Name:     "tmdb_movie_scifi",
			CacheKey: func() string { return tmdb.KeyDiscoverMovie(878) },
			Refresh: func(ctx context.Context) error {
				_, err := cachedTMDBClient.GetPopularMoviesByGenre(ctx, 878)
				return err
			},
		},
		{
			Name:     "tmdb_tv_action",
			CacheKey: func() string { return tmdb.KeyDiscoverTV(10759) },
			Refresh: func(ctx context.Context) error {
				_, err := cachedTMDBClient.GetPopularTVShowsByGenre(ctx, 10759)
				return err
			},
		},
		{
			Name:     "tmdb_tv_comedy",
			CacheKey: func() string { return tmdb.KeyDiscoverTV(35) },
			Refresh: func(ctx context.Context) error {
				_, err := cachedTMDBClient.GetPopularTVShowsByGenre(ctx, 35)
				return err
			},
		},
		{
			Name:     "tmdb_tv_drama",
			CacheKey: func() string { return tmdb.KeyDiscoverTV(18) },
			Refresh: func(ctx context.Context) error {
				_, err := cachedTMDBClient.GetPopularTVShowsByGenre(ctx, 18)
				return err
			},
		},
		{
			Name:     "tmdb_tv_mystery",
			CacheKey: func() string { return tmdb.KeyDiscoverTV(9648) },
			Refresh: func(ctx context.Context) error {
				_, err := cachedTMDBClient.GetPopularTVShowsByGenre(ctx, 9648)
				return err
			},
		},
		{
			Name:     "tmdb_anime",
			CacheKey: func() string { return tmdb.KeyDiscoverAnime() },
			Refresh: func(ctx context.Context) error {
				_, err := cachedTMDBClient.GetPopularAnime(ctx)
				return err
			},
		},
		{
			Name:     "anilist_popular",
			CacheKey: func() string { return anilist.KeyPopularAnime(1, 20) },
			Refresh: func(ctx context.Context) error {
				_, err := cachedAniListClient.GetPopularAnime(ctx, 1, 20)
				return err
			},
		},
		{
			Name:     "anilist_trending",
			CacheKey: func() string { return anilist.KeyTrendingAnime(1, 20) },
			Refresh: func(ctx context.Context) error {
				_, err := cachedAniListClient.GetTrendingAnime(ctx, 1, 20)
				return err
			},
		},
		{
			Name: "anilist_seasonal",
			CacheKey: func() string {
				year, season := anilist.CurrentSeason()
				return anilist.KeySeasonalAnime(year, season, 1, 20)
			},
			Refresh: func(ctx context.Context) error {
				year, season := anilist.CurrentSeason()
				_, err := cachedAniListClient.GetSeasonalAnime(ctx, year, season, 1, 20)
				return err
			},
		},
	})

	go func() {
		warmCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		sourceRefresher.WarmMissing(warmCtx)
	}()
	go sourceRefresher.Start(ctx)

	// Initialize metadata service and handler
	metadataService := metadata.NewService(redisClient, queries, cachedTMDBClient, cachedAniListClient, logger)
	metadataHandler := metadata.NewHandler(metadataService, logger)

	// Entities service (title management)
	entitiesService := entities.NewService(queries, cachedAniListClient, cachedTMDBClient, metadataService)
	entitiesHandler := entities.NewHandler(entitiesService)

	// Watch history service (with entities adapter)
	entitiesAdapter := &entitiesAdapter{svc: entitiesService}
	watchHistoryService := watchhistory.NewService(queries, entitiesAdapter, streamProducer)
	watchHistoryHandler := watchhistory.NewHandler(watchHistoryService)

	watchlistService := watchlist.NewService(queries, entitiesService)
	watchlistHandler := watchlist.NewHandler(watchlistService)

	// Onboarding service and handler
	onboardingService := onboarding.NewService(queries, cachedTMDBClient, cachedAniListClient, logger, memoryService)
	onboardingHandler := onboarding.NewHandler(onboardingService, logger)

	profileService := profile.NewService(queries, memoryService)
	profileHandler := profile.NewHandler(profileService)

	discoverService := discover.NewService(queries, dbPool, entitiesService, metadataService, cachedTMDBClient, cachedAniListClient, logger)
	discoverHandler := discover.NewHandler(discoverService)

	braveSearchAPIKey := env.GetString("BRAVE_SEARCH_API_KEY", "")
	if braveSearchAPIKey == "" {
		logger.Warn("BRAVE_SEARCH_API_KEY is missing; agent web_search tool will return a clear not-configured error")
	}
	webSearchClient := websearch.NewBraveClient(braveSearchAPIKey)

	// Chat service and handler (bounded SSE model loop)
	chatAPIKey := env.GetString("OPENAI_API_KEY", "")
	if chatAPIKey == "" {
		logger.Warn("OPENAI_API_KEY is missing; chat will return a clear provider-not-configured error")
	}
	toolRegistry, err := agent.NewReadOnlyRegistry(agent.ReadOnlyToolDeps{
		FeedProvider:              discoverService,
		RecommendationFeedBuilder: recommendation.NewFacade(discoverService),
		TitleSearcher:             entitiesService,
		TitleDetailer:             entitiesService,
		UserProfiler:              profileService,
		WatchHistoryReader:        watchHistoryService,
		WatchlistReader:           watchlistService,
		MemoryService:             memoryService,
		TMDBClient:                cachedTMDBClient,
		AniListClient:             cachedAniListClient,
		WebSearchClient:           webSearchClient,
	})
	if err != nil {
		logger.Fatal("Failed to build agent tool registry", "error", err)
	}
	chatModel := env.GetString("GOAI_MODEL", "gpt-5.4-mini")
	var chatRunner agent.Runner
	if chatAPIKey != "" {
		chatRuntime := agent.NewRuntime(chatModel, chatAPIKey)
		chatRuntime.SetRegistry(toolRegistry)
		chatRuntime.SetLogger(logger)
		chatRunner = chatRuntime
	}
	chatService := chat.NewService(chatModel, chatAPIKey, discoverService)
	chatService.SetStore(queries)
	chatService.SetLogger(logger)
	chatService.SetSessionMemory(memoryService)
	chatService.SetAgentRunner(chatRunner)
	chatService.SetDiscoverActionRecorder(discoverService)
	chatHandler := chat.NewHandler(chatService, logger)

	// Start metadata refresher in background
	metadataRefresher := metadata.NewRefresher(metadataService, queries, logger)
	go metadataRefresher.Start(ctx)

	// Create API
	api := NewAPI(logger, queries, redisClient, authHandler, authMiddleware, providerHandler, profileHandler, entitiesHandler, watchHistoryHandler, watchlistHandler, onboardingHandler, metadataHandler, discoverHandler, chatHandler)

	// Create HTTP server
	port := env.GetString("PORT", "8080")
	server := &http.Server{
		Addr:        ":" + port,
		Handler:     api.Router(),
		ReadTimeout: 15 * time.Second,
		// Keep write timeout unset so long-lived SSE responses are not cut off by the server.
		WriteTimeout: 0,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in goroutine
	go func() {
		logger.Info("Starting server", "port", port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("Server failed", "error", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("Shutting down server...")

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logger.Fatal("Server forced to shutdown", "error", err)
	}

	logger.Info("Server stopped")
}

func runStartupMigrations(dbURL string, logger *logging.Logger) {
	sqlDB, err := sql.Open("pgx", dbURL)
	if err != nil {
		logger.Fatal("Failed to open database for migrations", "error", err)
	}
	defer sqlDB.Close()

	goose.SetBaseFS(migrations.Migrations)
	if err := goose.SetDialect("postgres"); err != nil {
		logger.Fatal("Failed to set migration dialect", "error", err)
	}

	logger.Info("Running pending database migrations")
	if err := goose.Up(sqlDB, "."); err != nil {
		logger.Fatal("Database migrations failed", "error", err)
	}
	logger.Info("Database migrations complete")
}

func runMigrations() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: milo migrate [up|down|status]")
		os.Exit(1)
	}

	// Load .env
	godotenv.Load()

	dbURL := env.GetString("DATABASE_URL", "")
	if dbURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	// Open database with pgx stdlib driver
	sqlDB, err := sql.Open("pgx", dbURL)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer sqlDB.Close()

	// Set up goose with embedded migrations
	goose.SetBaseFS(migrations.Migrations)

	if err := goose.SetDialect("postgres"); err != nil {
		log.Fatalf("Failed to set dialect: %v", err)
	}

	command := os.Args[2]
	switch command {
	case "up":
		if err := goose.Up(sqlDB, "."); err != nil {
			log.Fatalf("Migration up failed: %v", err)
		}
		fmt.Println("Migrations applied successfully")
	case "down":
		if err := goose.Down(sqlDB, "."); err != nil {
			log.Fatalf("Migration down failed: %v", err)
		}
		fmt.Println("Migration rolled back successfully")
	case "status":
		if err := goose.Status(sqlDB, "."); err != nil {
			log.Fatalf("Migration status failed: %v", err)
		}
	default:
		fmt.Printf("Unknown command: %s\n", command)
		os.Exit(1)
	}
}
