package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestEpisodeOperationErrorsDoNotExposeInternals(t *testing.T) {
	for _, test := range []struct {
		name       string
		statusCode int
		err        error
		wantStatus int
		wantBody   string
	}{
		{name: "missing operation", statusCode: http.StatusNotFound, err: errEpisodeOperationNotFound, wantStatus: http.StatusNotFound, wantBody: `{"error":"operation_not_found"}`},
		{name: "database failure", statusCode: 0, err: errors.New("pq: relation private_schema.table does not exist"), wantStatus: http.StatusServiceUnavailable, wantBody: `{"error":"episode_write_unavailable"}`},
		{name: "unexpected not found", statusCode: http.StatusNotFound, err: errors.New("postgres internal detail"), wantStatus: http.StatusServiceUnavailable, wantBody: `{"error":"episode_write_unavailable"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			writeEpisodeOperationError(w, test.statusCode, test.err)
			if w.Code != test.wantStatus || !strings.Contains(w.Body.String(), test.wantBody) || strings.Contains(w.Body.String(), "private_schema") || strings.Contains(w.Body.String(), "postgres internal") {
				t.Fatalf("got %d %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestWriteWatchedEpisodeRequiresCompleteUnambiguousResult(t *testing.T) {
	responses := []string{
		`{"added":{"episodes":1},"not_found":{"shows":[],"movies":[],"episodes":[]}}`,
		`{"added":{"episodes":1},"not_found":{"shows":[],"movies":[{}],"episodes":[]}}`,
		`{"added":{"episodes":1},"not_found":{"shows":[],"anime":[],"episodes":[]}}`,
	}
	for i, body := range responses {
		t.Run(string(rune('a'+i)), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/sync/history" {
					t.Fatalf("unexpected provider request: %s %s", r.Method, r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(body))
			}))
			defer server.Close()
			p := provider{clientID: "fixture", client: server.Client(), apiBase: server.URL}
			accepted, rejected, err := p.writeWatchedEpisode(context.Background(), "access", watchedEpisodeRequest{Type: "anime", ID: "123", Numbering: "absolute", Number: 403})
			if i == 0 && (err != nil || !accepted || rejected) {
				t.Fatalf("valid acceptance = (%t,%t,%v)", accepted, rejected, err)
			}
			if i == 1 && (err != nil || accepted || rejected) {
				t.Fatalf("conflicting result must stay ambiguous = (%t,%t,%v)", accepted, rejected, err)
			}
			if i == 2 && err == nil {
				t.Fatal("response missing required movies list was accepted")
			}
		})
	}
}

func TestVerifyWatchedEpisodeReadsAnimeNativeCoordinate(t *testing.T) {
	tests := []struct {
		name      string
		item      string
		watched   bool
		unwatched bool
		wantErr   bool
	}{
		{name: "canonical show wrapper and flat episodes", item: `{"show":{"ids":{"simkl":123}},"episodes":[{"number":403,"watched_at":"2026-11-29T00:00:00Z"}]}`, watched: true},
		{name: "anime wrapper and native pseudo-season", item: `{"anime":{"ids":{"simkl":123}},"seasons":[{"number":1,"episodes":[{"number":403,"watched_at":null}]}]}`, unwatched: true},
		{name: "conflicting wrapper IDs", item: `{"show":{"ids":{"simkl":123}},"anime":{"ids":{"simkl":456}},"episodes":[{"number":403,"watched_at":"2026-11-29T00:00:00Z"}]}`, wantErr: true},
		{name: "ambiguous mapped seasons", item: `{"show":{"ids":{"simkl":123}},"seasons":[{"number":1,"episodes":[{"number":403,"watched_at":"2026-11-29T00:00:00Z"}]},{"number":2,"episodes":[]}]}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/sync/all-items/anime" {
					t.Fatalf("unexpected provider request: %s %s", r.Method, r.URL.Path)
				}
				query, _ := url.ParseQuery(r.URL.RawQuery)
				if query.Get("extended") != "full" || query.Get("include_all_episodes") != "original" || query.Get("episode_watched_at") != "yes" {
					t.Fatalf("incomplete watched readback query: %s", r.URL.RawQuery)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"anime":[` + test.item + `]}`))
			}))
			defer server.Close()
			p := provider{clientID: "fixture", client: server.Client(), apiBase: server.URL}
			watched, unwatched, err := p.verifyWatchedEpisode(context.Background(), "access", watchedEpisodeRequest{Type: "anime", ID: "123", Numbering: "absolute", Number: 403})
			if (err != nil) != test.wantErr || watched != test.watched || unwatched != test.unwatched {
				t.Fatalf("anime coordinate result = (%t,%t,%v)", watched, unwatched, err)
			}
		})
	}
}
