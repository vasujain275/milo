package main

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/vasujain275/milo/internal/utils"
)

type databaseReadiness interface {
	PingContext(context.Context) error
}

// API serves only process liveness and PostgreSQL readiness during the pivot.
type API struct {
	db     databaseReadiness
	router *chi.Mux
}

func NewAPI(db databaseReadiness) *API {
	a := &API{db: db}
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Logger, middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"http://localhost:*", "https://*.milo.app"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
		ExposedHeaders:   []string{"Link", "X-Request-ID"},
		AllowCredentials: true,
		MaxAge:           300,
	}))
	r.Get("/health", a.handleHealth)
	r.Get("/ready", a.handleReady)
	a.router = r
	return a
}

func (a *API) Router() *chi.Mux { return a.router }

func (a *API) handleHealth(w http.ResponseWriter, _ *http.Request) {
	utils.WriteSuccess(w, http.StatusOK, map[string]string{"status": "healthy", "service": "milo-api"})
}

func (a *API) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if a.db == nil || a.db.PingContext(ctx) != nil {
		utils.WriteError(w, http.StatusServiceUnavailable, "database not ready")
		return
	}
	utils.WriteSuccess(w, http.StatusOK, map[string]string{"status": "ready"})
}
