package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/redis/go-redis/v9"

	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/utils"
)

// API holds all dependencies for the HTTP server
type API struct {
	logger *logging.Logger
	db     *postgres.Queries
	redis  *redis.Client
	router *chi.Mux
}

// NewAPI creates a new API instance with all dependencies
func NewAPI(logger *logging.Logger, db *postgres.Queries, redis *redis.Client) *API {
	api := &API{
		logger: logger,
		db:     db,
		redis:  redis,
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
	r.Use(middleware.Compress(5))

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

		// Auth routes (to be implemented)
		// r.Route("/auth", func(r chi.Router) {
		// 	r.Get("/anilist", a.handleAniListAuth)
		// 	r.Get("/anilist/callback", a.handleAniListCallback)
		// 	r.Get("/trakt", a.handleTraktAuth)
		// 	r.Get("/trakt/callback", a.handleTraktCallback)
		// 	r.Post("/refresh", a.handleRefreshToken)
		// 	r.Post("/logout", a.handleLogout)
		// })

		// Protected routes (to be implemented)
		// r.Group(func(r chi.Router) {
		// 	r.Use(a.authMiddleware)
		//
		// 	// Chat routes
		// 	r.Route("/chat", func(r chi.Router) {
		// 		r.Post("/", a.handleChat)
		// 		r.Get("/conversations", a.handleListConversations)
		// 		r.Get("/conversations/{id}", a.handleGetConversation)
		// 	})
		//
		// 	// User routes
		// 	r.Route("/user", func(r chi.Router) {
		// 		r.Get("/profile", a.handleGetProfile)
		// 		r.Patch("/preferences", a.handleUpdatePreferences)
		// 		r.Get("/watchlist", a.handleGetWatchlist)
		// 		r.Post("/watchlist", a.handleAddToWatchlist)
		// 	})
		// })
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
