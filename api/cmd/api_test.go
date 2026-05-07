package main

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/watchlist"
)

func TestAPIRegistersWatchlistRoutes(t *testing.T) {
	api := NewAPI(
		&logging.Logger{},
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		watchlist.NewHandler(nil),
		nil,
		nil,
		nil,
		nil,
	)

	seen := map[string]bool{}
	err := chi.Walk(api.Router(), func(method string, route string, handler http.Handler, middlewares ...func(http.Handler) http.Handler) error {
		if route == "/api/v1/watchlist" || route == "/api/v1/watchlist/{titleId}" {
			seen[method+" "+route] = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Walk() error = %v", err)
	}
	for _, want := range []string{"GET /api/v1/watchlist", "DELETE /api/v1/watchlist/{titleId}"} {
		if !seen[want] {
			t.Fatalf("missing route %q", want)
		}
	}
}
