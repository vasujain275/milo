package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/redis/go-redis/v9"

	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/chat"
	"github.com/vasujain275/milo/internal/discover"
	"github.com/vasujain275/milo/internal/entities"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/metadata"
	"github.com/vasujain275/milo/internal/onboarding"
	"github.com/vasujain275/milo/internal/profile"
	"github.com/vasujain275/milo/internal/providers"
	"github.com/vasujain275/milo/internal/utils"
	"github.com/vasujain275/milo/internal/watchhistory"
	"github.com/vasujain275/milo/internal/watchlist"
)

// API holds all dependencies for the HTTP server
type API struct {
	logger              *logging.Logger
	db                  *postgres.Queries
	redis               *redis.Client
	authHandler         *auth.Handler
	authMiddleware      *auth.Middleware
	providerHandler     *providers.Handler
	profileHandler      *profile.Handler
	entitiesHandler     *entities.Handler
	watchHistoryHandler *watchhistory.Handler
	watchlistHandler    *watchlist.Handler
	onboardingHandler   *onboarding.Handler
	metadataHandler     *metadata.Handler
	discoverHandler     *discover.Handler
	chatHandler         *chat.Handler
	router              *chi.Mux
}

// NewAPI creates a new API instance with all dependencies
func NewAPI(
	logger *logging.Logger,
	db *postgres.Queries,
	redis *redis.Client,
	authHandler *auth.Handler,
	authMiddleware *auth.Middleware,
	providerHandler *providers.Handler,
	profileHandler *profile.Handler,
	entitiesHandler *entities.Handler,
	watchHistoryHandler *watchhistory.Handler,
	watchlistHandler *watchlist.Handler,
	onboardingHandler *onboarding.Handler,
	metadataHandler *metadata.Handler,
	discoverHandler *discover.Handler,
	chatHandler *chat.Handler,
) *API {
	api := &API{
		logger:              logger,
		db:                  db,
		redis:               redis,
		authHandler:         authHandler,
		authMiddleware:      authMiddleware,
		providerHandler:     providerHandler,
		profileHandler:      profileHandler,
		entitiesHandler:     entitiesHandler,
		watchHistoryHandler: watchHistoryHandler,
		watchlistHandler:    watchlistHandler,
		onboardingHandler:   onboardingHandler,
		metadataHandler:     metadataHandler,
		discoverHandler:     discoverHandler,
		chatHandler:         chatHandler,
	}
	api.setupRouter()
	return api
}

// Router returns the chi router
func (a *API) Router() *chi.Mux {
	return a.router
}

// setupRouter configures all routes and middleware
func (a *API) setupRouter() {
	r := chi.NewRouter()

	// Global middleware
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// CORS configuration
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"http://localhost:*", "https://*.milo.app"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
		ExposedHeaders:   []string{"Link", "X-Request-ID"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// Health check routes (no auth required)
	r.Get("/health", a.handleHealth)
	r.Get("/ready", a.handleReady)

	// API v1 routes
	r.Route("/api/v1", func(r chi.Router) {
		// Public routes
		r.Get("/health", a.handleHealth)

		// Auth routes (public)
		r.Route("/auth", func(r chi.Router) {
			r.Post("/google", a.authHandler.GoogleAuth)
			r.Post("/refresh", a.authHandler.Refresh)

			// Protected auth routes
			r.Group(func(r chi.Router) {
				r.Use(a.authMiddleware.RequireAuth)
				r.Post("/logout", a.authHandler.Logout)
				r.Post("/logout-all", a.authHandler.LogoutAll)
				r.Get("/sessions", a.authHandler.GetSessions)
				r.Post("/sessions/{id}/revoke", a.authHandler.RevokeSession)
			})
		})

		// Provider OAuth routes (all protected)
		r.Route("/providers", func(r chi.Router) {
			r.Use(a.authMiddleware.RequireAuth)
			r.Get("/", a.providerHandler.ListConnections)
			r.Get("/{provider}/auth", a.providerHandler.GetAuthURL)
			r.Post("/{provider}/callback", a.providerHandler.Callback)
			r.Delete("/{provider}", a.providerHandler.Disconnect)
			r.Get("/{provider}/token", a.providerHandler.GetToken)
			r.Post("/{provider}/refresh", a.providerHandler.RefreshToken)
		})

		// Entities routes (title management)
		r.Route("/titles", func(r chi.Router) {
			r.Use(a.authMiddleware.RequireAuth)
			r.Get("/search", a.entitiesHandler.SearchTitles)
			r.Get("/{id}", a.entitiesHandler.GetTitleByID)
			r.Get("/{id}/detail", a.entitiesHandler.GetTitleDetailByID)
			r.Post("/", a.entitiesHandler.CreateTitle)
			r.Get("/provider/{provider}/{provider_id}", a.entitiesHandler.GetOrCreateByProviderID)
		})

		// Watch history routes
		r.Route("/watch", func(r chi.Router) {
			r.Use(a.authMiddleware.RequireAuth)
			r.Post("/log", a.watchHistoryHandler.LogWatch)
			r.Get("/history", a.watchHistoryHandler.GetHistory)
			r.Get("/history/{title_id}", a.watchHistoryHandler.GetTitleStatus)
			r.Put("/history/{title_id}", a.watchHistoryHandler.UpdateProgress)
			r.Delete("/history/{title_id}", a.watchHistoryHandler.RemoveFromHistory)
			r.Post("/import/{provider}", a.watchHistoryHandler.ImportFromProvider)
		})

		// Watchlist routes
		r.Group(func(r chi.Router) {
			r.Use(a.authMiddleware.RequireAuth)
			r.Get("/watchlist", a.watchlistHandler.GetWatchlist)
			r.Delete("/watchlist/{titleId}", a.watchlistHandler.RemoveWatchlistItem)
		})

		// Onboarding routes
		r.Route("/onboarding", func(r chi.Router) {
			r.Get("/posters", a.onboardingHandler.GetPosterFeed)
			r.Group(func(r chi.Router) {
				r.Use(a.authMiddleware.RequireAuth)
				r.Get("/status", a.onboardingHandler.GetStatus)
				r.Put("/nickname", a.onboardingHandler.SetNickname)
				r.Put("/intent", a.onboardingHandler.SetIntent)

				// Quiz endpoints
				r.Route("/quiz", func(r chi.Router) {
					r.Get("/questions", a.onboardingHandler.GetQuestions)
					r.Get("/content/{genre}", a.onboardingHandler.GetContentOptions)
					r.Post("/submit", a.onboardingHandler.SubmitQuiz)
				})
			})
		})

		// Metadata routes
		r.Route("/metadata", func(r chi.Router) {
			r.Use(a.authMiddleware.RequireAuth)
			r.Get("/{provider}/{id}", a.metadataHandler.GetMetadata)
		})

		// Profile route
		r.Group(func(r chi.Router) {
			r.Use(a.authMiddleware.RequireAuth)
			r.Get("/profile", a.profileHandler.GetProfile)
			r.Get("/profile/memory", a.profileHandler.GetMemory)
			r.Patch("/profile/memory/facts/{id}", a.profileHandler.UpdateMemoryFact)
			r.Delete("/profile/memory/facts/{id}", a.profileHandler.DeleteMemoryFact)
			r.Post("/profile/memory/proposals/{id}/confirm", a.profileHandler.ConfirmMemoryProposal)
			r.Post("/profile/memory/proposals/{id}/dismiss", a.profileHandler.DismissMemoryProposal)
		})

		// Discover routes
		r.Group(func(r chi.Router) {
			r.Use(a.authMiddleware.RequireAuth)
			r.Get("/discover", a.discoverHandler.GetDiscover)
			r.Post("/discover/actions", a.discoverHandler.PostAction)
			r.Post("/discover/refresh", a.discoverHandler.RefreshDiscover)
		})

		// Chat routes (authenticated)
		r.Group(func(r chi.Router) {
			r.Use(a.authMiddleware.RequireAuth)
			r.Route("/chat", func(r chi.Router) {
				r.Get("/messages", a.chatHandler.ListMessages)
				r.Post("/messages", a.chatHandler.SendMessage)
				r.Get("/runs/{runId}/events", a.chatHandler.StreamRunEvents)
				r.Post("/runs/{runId}/stop", a.chatHandler.StopRun)
				r.Post("/actions/{actionId}/confirm", a.chatHandler.ConfirmAction)
				r.Post("/actions/{actionId}/cancel", a.chatHandler.CancelAction)
			})
		})

	})

	a.router = r
}

// handleHealth returns a simple health check response
func (a *API) handleHealth(w http.ResponseWriter, r *http.Request) {
	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data: map[string]string{
			"status":  "healthy",
			"service": "milo-api",
		},
	})
}

// handleReady checks if all dependencies are ready
func (a *API) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Check Redis
	if err := a.redis.Ping(ctx).Err(); err != nil {
		utils.WriteJSON(w, http.StatusServiceUnavailable, utils.Response{
			Success: false,
			Error:   "Redis not ready",
		})
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data: map[string]string{
			"status": "ready",
		},
	})
}
