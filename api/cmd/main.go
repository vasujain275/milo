package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"

	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/env"
	"github.com/vasujain275/milo/internal/logging"
)

func main() {
	_ = godotenv.Load()
	logger := logging.New(env.GetString("ENV", "development"))
	defer func() { _ = logger.Sync() }()

	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if len(os.Args) != 3 || os.Args[2] != "up" {
			logger.Error("usage: milo migrate up")
			os.Exit(2)
		}
		if err := runMigrations(); err != nil {
			logger.Error("database migration failed", "reason", err.Error())
			os.Exit(1)
		}
		logger.Info("database migrations complete")
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "admin-recover" {
		if len(os.Args) != 2 {
			logger.Error("usage: milo admin-recover")
			os.Exit(2)
		}
		if err := runAdminRecovery(); err != nil {
			logger.Error("admin recovery failed", "reason", err.Error())
			os.Exit(1)
		}
		return
	}

	databaseURL := env.GetString("DATABASE_URL", "")
	if databaseURL == "" {
		logger.Error("DATABASE_URL is required")
		os.Exit(1)
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		logger.Error("database initialization failed", "reason", "DATABASE_URL is invalid; check its format (credentials redacted)")
		os.Exit(1)
	}
	defer db.Close()

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 15*time.Second)
	err = postgres.PrepareSchema(startupCtx, db, env.GetBool("AUTO_MIGRATE", false))
	cancelStartup()
	if err != nil {
		logger.Error("database schema preflight failed", "reason", schemaFailureReason(err))
		os.Exit(1)
	}

	authConfig := auth.Config{
		ClientID:                    env.GetString("SIMKL_CLIENT_ID", ""),
		ClientSecret:                env.GetString("SIMKL_CLIENT_SECRET", ""),
		RedirectURL:                 env.GetString("SIMKL_REDIRECT_URL", ""),
		TokenEncryptKey:             env.GetString("SIMKL_TOKEN_ENCRYPTION_KEY", ""),
		SetupCredential:             env.GetString("SIMKL_SETUP_CREDENTIAL", ""),
		SpeechProvider:              env.GetString("SPEECH_PROVIDER", "disabled"),
		SpeechAPIKey:                env.GetString("SPEECH_API_KEY", ""),
		SpeechEndpoint:              env.GetString("SPEECH_ENDPOINT", ""),
		SpeechModel:                 env.GetString("SPEECH_MODEL", ""),
		ConversationProvider:        env.GetString("CONVERSATION_PROVIDER", "disabled"),
		ConversationAPIKey:          env.GetString("CONVERSATION_API_KEY", ""),
		ConversationEndpoint:        env.GetString("CONVERSATION_ENDPOINT", ""),
		ConversationModel:           env.GetString("CONVERSATION_MODEL", ""),
		AIWorkflowsEnabled:          env.GetBool("AI_WORKFLOWS_ENABLED", false),
		TonightAIEnabled:            env.GetBool("TONIGHT_AI_ENABLED", false),
		RecommendationRankerEnabled: env.GetBool("RECOMMENDATION_RANKER_ENABLED", false),
	}
	var adminExists bool
	if err := db.QueryRowContext(context.Background(), `SELECT EXISTS (SELECT 1 FROM public.simkl_admin WHERE singleton)`).Scan(&adminExists); err != nil {
		logger.Error("auth setup check failed")
		os.Exit(1)
	}
	if err := authConfig.Validate(!adminExists); err != nil {
		logger.Error("auth configuration invalid", "reason", err.Error())
		os.Exit(1)
	}
	authHandler, err := auth.NewHandler(db, authConfig)
	if err != nil {
		logger.Error("auth initialization failed", "reason", err.Error())
		os.Exit(1)
	}
	api := NewAPI(db, authHandler, true)
	port := env.GetString("PORT", "8080")
	server := &http.Server{
		Addr:         ":" + port,
		Handler:      api.Router(),
		ReadTimeout:  20 * time.Second,
		WriteTimeout: 45 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() { serverErr <- server.ListenAndServe() }()
	logger.Info("starting server", "port", port)
	logger.Info("recommendation ranking mode", "enabled", authConfig.RecommendationRankerEnabled)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(quit)
	telemetryTicker := time.NewTicker(recommendationTelemetryInterval)
	defer telemetryTicker.Stop()
	telemetryWindowStart := time.Now()
	for {
		var shutdownSignal os.Signal
		select {
		case shutdownSignal = <-quit:
			logger.Info("shutting down server", "signal", shutdownSignal.String())
		case err := <-serverErr:
			if !errors.Is(err, http.ErrServerClosed) {
				logger.Error("http server failed")
				os.Exit(1)
			}
			return
		case <-telemetryTicker.C:
			windowEnd := time.Now()
			logRecommendationTelemetry(logger, authHandler, windowEnd.Sub(telemetryWindowStart))
			telemetryWindowStart = windowEnd
		}
		if shutdownSignal != nil {
			break
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("http server shutdown failed")
		os.Exit(1)
	}
	logRecommendationTelemetry(logger, authHandler, time.Since(telemetryWindowStart))
}

const recommendationTelemetryInterval = 5 * time.Minute

func logRecommendationTelemetry(logger *logging.Logger, handler *auth.Handler, window time.Duration) {
	windowSeconds := recommendationTelemetryWindowSeconds(window)
	aggregateCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	outcomes, err := handler.RecommendationOutcomeMetrics(aggregateCtx)
	cancel()
	if err == nil {
		logger.Info("recommendation outcome aggregates",
			"surface", "AllRecommendationSurfaces",
			"active_cards", outcomes.ActiveCards,
			"loved", outcomes.Loved,
			"not_for_me", outcomes.NotForMe,
			"not_tonight", outcomes.NotTonight,
			"watched", outcomes.Watched,
			"rating_positive", outcomes.RatingPositive,
			"rating_neutral", outcomes.RatingNeutral,
			"rating_negative", outcomes.RatingNegative,
		)
	} else {
		logger.Warn("recommendation outcome aggregates unavailable")
	}
	for _, row := range handler.DrainRecommendationTelemetry() {
		logger.Info("recommendation telemetry interval",
			"window_seconds", windowSeconds,
			"surface", row.Surface,
			"cohort", row.Cohort,
			"successful_responses", row.SuccessfulResponses,
			"shown_outputs", row.ShownOutputs,
			"empty_outputs", row.EmptyOutputs,
			"preference_retrievals", row.PreferenceRetrievals,
			"enabled_empty_retrievals", row.EnabledEmptyRetrievals,
			"taste_reason_like", row.TasteReasonLike,
			"taste_reason_avoid", row.TasteReasonAvoid,
			"tonight_requests", row.TonightRequests,
			"tonight_success", row.TonightSuccess,
			"tonight_no_fit", row.TonightNoFit,
			"tonight_disabled", row.TonightDisabled,
			"tonight_misconfigured", row.TonightMisconfigured,
			"tonight_unavailable", row.TonightUnavailable,
			"tonight_timeout", row.TonightTimeout,
			"tonight_canceled", row.TonightCanceled,
			"tonight_in_progress", row.TonightInProgress,
			"tonight_other", row.TonightOther,
			"tonight_selector_calls", row.TonightSelectorCalls,
			"tonight_fresh_impressions", row.TonightFreshImpressions,
			"tonight_replays", row.TonightReplays,
			"tonight_usage_known_calls", row.TonightUsageKnownCalls,
			"tonight_usage_unknown_calls", row.TonightUsageUnknownCalls,
			"tonight_input_tokens", row.TonightInputTokens,
			"tonight_output_tokens", row.TonightOutputTokens,
			"tonight_latency_buckets", row.TonightLatencyBuckets,
		)
	}
}

func recommendationTelemetryWindowSeconds(window time.Duration) int {
	seconds := int(window / time.Second)
	if window%time.Second != 0 {
		seconds++
	}
	if seconds < 1 {
		return 1
	}
	return seconds
}

func runMigrations() error {
	databaseURL := env.GetString("DATABASE_URL", "")
	if databaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return errors.New("DATABASE_URL is invalid; check its format (credentials redacted)")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	if err := postgres.PrepareSchema(ctx, db, true); err != nil {
		return errors.New(schemaFailureReason(err))
	}
	return nil
}

func schemaFailureReason(err error) string {
	switch postgres.SchemaErrorKind(err) {
	case "legacy":
		return "database contains the legacy Milo schema; use a fresh dedicated database"
	case "unknown":
		return "database contains unknown or ambiguous objects; inspect it and use a fresh dedicated database"
	case "uninitialized":
		return "SIMKL schema is not initialized; run `milo migrate up` or set AUTO_MIGRATE=true"
	case "config":
		return "database schema configuration is invalid; check the public search_path and connection pool settings"
	case "connectivity":
		return "cannot reach PostgreSQL; check DATABASE_URL, network access, and database credentials"
	case "migration":
		return "SIMKL schema migration failed; inspect PostgreSQL logs and retry `milo migrate up`"
	default:
		return "database schema preflight failed; inspect PostgreSQL state and configuration"
	}
}
