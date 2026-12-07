//go:build integration

package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/auth"
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		log.Fatal("test database initialization failed")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	if err := postgres.PrepareSchema(ctx, db, true); err != nil {
		cancel()
		log.Fatal("test API schema initialization failed")
	}
	cancel()
	config := auth.Config{
		ClientID:             os.Getenv("SIMKL_CLIENT_ID"),
		ClientSecret:         os.Getenv("SIMKL_CLIENT_SECRET"),
		RedirectURL:          os.Getenv("SIMKL_REDIRECT_URL"),
		TokenEncryptKey:      os.Getenv("SIMKL_TOKEN_ENCRYPTION_KEY"),
		SetupCredential:      os.Getenv("SIMKL_SETUP_CREDENTIAL"),
		SpeechProvider:       os.Getenv("SPEECH_PROVIDER"),
		SpeechAPIKey:         os.Getenv("SPEECH_API_KEY"),
		SpeechEndpoint:       os.Getenv("SPEECH_ENDPOINT"),
		SpeechModel:          os.Getenv("SPEECH_MODEL"),
		ConversationProvider: os.Getenv("CONVERSATION_PROVIDER"),
		AIWorkflowsEnabled:   os.Getenv("AI_WORKFLOWS_ENABLED") == "true",
		TonightAIEnabled:     os.Getenv("TONIGHT_AI_ENABLED") == "true",
		ConversationAPIKey:   os.Getenv("CONVERSATION_API_KEY"),
		ConversationEndpoint: os.Getenv("CONVERSATION_ENDPOINT"),
		ConversationModel:    os.Getenv("CONVERSATION_MODEL"),
	}
	h, err := auth.NewHandlerForTest(db, config, os.Getenv("MILO_TEST_SIMKL_ORIGIN"), os.Getenv("MILO_TEST_SIMKL_BROWSER_ORIGIN"), os.Getenv("MILO_TEST_TLS_CA"))
	if err != nil {
		log.Fatal("test API auth initialization failed")
	}
	if origin := os.Getenv("MILO_TEST_DISCOVERY_ORIGIN"); origin != "" {
		if err := auth.ConfigureDiscoveryForTest(h, origin); err != nil {
			log.Fatal("test API discovery fixture initialization failed")
		}
	}
	if os.Getenv("MILO_TEST_SPEECH_FIXTURE") == "1" {
		script := os.Getenv("MILO_TEST_SPEECH_TRANSCRIPTS")
		if script == "" {
			script = "Mark this episode watched|yes"
		}
		transcripts, err := auth.ParseSpeechFixtureTranscriptsForTest(script)
		if err != nil {
			log.Fatal("test speech fixture configuration invalid")
		}
		failureStatus, err := strconv.Atoi(os.Getenv("MILO_TEST_SPEECH_STATUS"))
		if err != nil && os.Getenv("MILO_TEST_SPEECH_STATUS") != "" {
			log.Fatal("test speech fixture configuration invalid")
		}
		closeSpeech, err := auth.ConfigureSpeechFixtureForTest(h, transcripts, failureStatus)
		if err != nil {
			log.Fatal("test speech fixture initialization failed")
		}
		defer closeSpeech()
		log.Print("integration speech fixture enabled")
	}
	if os.Getenv("MILO_TEST_CONVERSATION_FIXTURE") == "1" {
		if err := auth.ConfigureConversationFixtureForTest(h); err != nil {
			log.Fatal("test conversation fixture initialization failed")
		}
		log.Print("integration conversation fixture enabled")
	}
	r := chi.NewRouter()
	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/ready", func(w http.ResponseWriter, req *http.Request) {
		pingCtx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		if db.PingContext(pingCtx) != nil {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/instance", h.Instance)
		r.Post("/auth/attempts", h.CreateAttempt)
		r.Get("/auth/simkl/callback", h.Callback)
		r.Post("/auth/attempts/{id}/complete", h.CompleteAttempt)
		r.Delete("/auth/attempts/{id}", h.DeleteAttempt)
		r.Get("/session", h.Session)
		r.Post("/session/logout", h.Logout)
		r.Route("/admin", func(r chi.Router) {
			r.Get("/invites", h.ListInvites)
			r.Post("/invites", h.CreateInvite)
			r.Delete("/invites/{id}", h.RevokeInvite)
			r.Get("/members", h.ListMembers)
			r.Delete("/members/{id}", h.RevokeMember)
		})
		r.Get("/library", h.Library)
		r.Post("/library/refresh", h.RefreshLibrary)
		r.Get("/next-up", h.NextUp)
		r.Post("/commands/resolve", h.ResolveCommand)
		r.Post("/commands/confirm", h.ConfirmCommand)
		r.Post("/commands/cancel", h.CancelCommand)
		r.Post("/commands/transcribe", h.Transcribe)
		r.Post("/episodes/watched", h.WatchEpisode)
		r.Get("/search", h.SearchTitles)
		r.Get("/titles/{type}/{id}", h.TitleDetails)
		r.Post("/watchlist/operations", h.WatchlistOperation)
		r.Get("/discovery", h.Discovery)
		r.Get("/recommendations", h.Recommendations)
		r.Post("/recommendations/tonight", h.Tonight)
		r.Post("/recommendations/feedback", h.SubmitRecommendationFeedback)
		r.Get("/recommendations/feedback/{candidate_impression_id}", h.GetRecommendationFeedback)
		r.Put("/recommendations/feedback/{candidate_impression_id}", h.ReviseRecommendationFeedback)
		r.Delete("/recommendations/feedback/{candidate_impression_id}", h.DeleteRecommendationFeedback)
		r.Get("/taste-memory", h.TasteMemory)
		r.Put("/taste-memory", h.TasteMemory)
		r.Get("/taste-preferences", h.TastePreferences)
		r.Post("/taste-preferences", h.CreateTastePreference)
		r.Put("/taste-preferences/{id}", h.UpdateTastePreference)
		r.Delete("/taste-preferences", h.DeleteTastePreferences)
		r.Delete("/taste-preferences/{id}", h.DeleteTastePreference)
		r.Post("/conversation/turn", h.ConversationTurn)
		r.Route("/conversation/threads", func(r chi.Router) {
			r.Post("/", h.CreateConversationThread)
			r.Get("/", h.ListConversationThreads)
			r.Route("/{threadID}", func(r chi.Router) {
				r.Get("/", h.GetConversationThread)
				r.Delete("/", h.DeleteConversationThread)
				r.Route("/proposals/{proposalID}", func(r chi.Router) {
					r.Get("/", h.GetConversationProposal)
					r.Post("/confirm", h.ConfirmConversationProposal)
					r.Post("/cancel", h.CancelConversationProposal)
					r.Post("/verify", h.VerifyConversationProposal)
					r.Post("/retry", h.RetryConversationProposal)
				})
				r.Route("/taste-proposals/{proposalID}", func(r chi.Router) {
					r.Post("/confirm", h.ConfirmTasteProposal)
					r.Post("/cancel", h.CancelTasteProposal)
				})
				r.Post("/turns", h.ConversationThreadTurn)
				r.Post("/turns/{turnID}/cancel", h.CancelConversationThreadTurn)
			})
		})
	})
	addr := os.Getenv("MILO_TEST_LISTEN")
	if addr == "" {
		addr = "0.0.0.0:18443"
	}
	server := &http.Server{Addr: addr, Handler: r, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 45 * time.Second}
	log.Printf("integration API listening on %s", addr)
	if err := server.ListenAndServeTLS(os.Getenv("MILO_TEST_TLS_CERT"), os.Getenv("MILO_TEST_TLS_KEY")); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal("test API listener failed")
	}
}
