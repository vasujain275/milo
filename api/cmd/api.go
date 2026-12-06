package main

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/utils"
)

type databaseReadiness interface {
	PingContext(context.Context) error
}

// API serves only process liveness and PostgreSQL readiness during the pivot.
type API struct {
	db        databaseReadiness
	authReady bool
	auth      *auth.Handler
	router    *chi.Mux
}

func NewAPI(db databaseReadiness, authHandler *auth.Handler, authReady bool) *API {
	a := &API{db: db, auth: authHandler, authReady: authReady}
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer)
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
	if authHandler != nil {
		r.Route("/api/v1", func(r chi.Router) {
			r.Get("/instance", authHandler.Instance)
			r.Post("/auth/attempts", authHandler.CreateAttempt)
			r.Get("/auth/simkl/callback", authHandler.Callback)
			r.Post("/auth/attempts/{id}/complete", authHandler.CompleteAttempt)
			r.Delete("/auth/attempts/{id}", authHandler.DeleteAttempt)
			r.Get("/session", authHandler.Session)
			r.Post("/session/logout", authHandler.Logout)
			r.Route("/admin", func(r chi.Router) {
				r.Get("/invites", authHandler.ListInvites)
				r.Post("/invites", authHandler.CreateInvite)
				r.Delete("/invites/{id}", authHandler.RevokeInvite)
				r.Get("/members", authHandler.ListMembers)
				r.Delete("/members/{id}", authHandler.RevokeMember)
			})
			r.Get("/library", authHandler.Library)
			r.Post("/library/refresh", authHandler.RefreshLibrary)
			r.Get("/next-up", authHandler.NextUp)
			r.Post("/commands/resolve", authHandler.ResolveCommand)
			r.Post("/commands/confirm", authHandler.ConfirmCommand)
			r.Post("/commands/cancel", authHandler.CancelCommand)
			r.Post("/commands/transcribe", authHandler.Transcribe)
			r.Post("/episodes/watched", authHandler.WatchEpisode)
			r.Get("/search", authHandler.SearchTitles)
			r.Get("/titles/{type}/{id}", authHandler.TitleDetails)
			r.Post("/watchlist/operations", authHandler.WatchlistOperation)
			r.Get("/discovery", authHandler.Discovery)
			r.Get("/recommendations", authHandler.Recommendations)
			r.Post("/recommendations/tonight", authHandler.Tonight)
			r.Post("/recommendations/feedback", authHandler.SubmitRecommendationFeedback)
			r.Get("/recommendations/feedback/{candidate_impression_id}", authHandler.GetRecommendationFeedback)
			r.Put("/recommendations/feedback/{candidate_impression_id}", authHandler.ReviseRecommendationFeedback)
			r.Delete("/recommendations/feedback/{candidate_impression_id}", authHandler.DeleteRecommendationFeedback)
			r.Get("/taste-memory", authHandler.TasteMemory)
			r.Put("/taste-memory", authHandler.TasteMemory)
			r.Get("/taste-preferences", authHandler.TastePreferences)
			r.Post("/taste-preferences", authHandler.CreateTastePreference)
			r.Put("/taste-preferences/{id}", authHandler.UpdateTastePreference)
			r.Delete("/taste-preferences", authHandler.DeleteTastePreferences)
			r.Delete("/taste-preferences/{id}", authHandler.DeleteTastePreference)
			r.Post("/conversation/turn", authHandler.ConversationTurn)
			r.Route("/conversation/threads", func(r chi.Router) {
				r.Post("/", authHandler.CreateConversationThread)
				r.Get("/", authHandler.ListConversationThreads)
				r.Route("/{threadID}", func(r chi.Router) {
					r.Get("/", authHandler.GetConversationThread)
					r.Delete("/", authHandler.DeleteConversationThread)
					r.Route("/proposals/{proposalID}", func(r chi.Router) {
						r.Get("/", authHandler.GetConversationProposal)
						r.Post("/confirm", authHandler.ConfirmConversationProposal)
						r.Post("/cancel", authHandler.CancelConversationProposal)
						r.Post("/verify", authHandler.VerifyConversationProposal)
						r.Post("/retry", authHandler.RetryConversationProposal)
					})
					r.Route("/taste-proposals/{proposalID}", func(r chi.Router) {
						r.Post("/confirm", authHandler.ConfirmTasteProposal)
						r.Post("/cancel", authHandler.CancelTasteProposal)
					})
					r.Post("/turns", authHandler.ConversationThreadTurn)
					r.Post("/turns/{turnID}/cancel", authHandler.CancelConversationThreadTurn)
				})
			})
		})
	}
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
	if !a.authReady {
		utils.WriteError(w, http.StatusServiceUnavailable, "auth configuration not ready")
		return
	}
	utils.WriteSuccess(w, http.StatusOK, map[string]string{"status": "ready"})
}
