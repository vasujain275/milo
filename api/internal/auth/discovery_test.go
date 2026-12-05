package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDecodeDiscoveryFeedBoundsAndMapsSections(t *testing.T) {
	var rows []string
	for id := 1; id <= discoveryMaxFeedItems; id++ {
		rows = append(rows, `{"title":"Movie `+strconv.Itoa(id)+`","year":2024,"poster":"18/abc123","url":"/movies/`+strconv.Itoa(id)+`/movie","genres":["Drama","Drama"],"runtime":"1h 45m","ids":{"simkl_id":`+strconv.Itoa(id)+`}}`)
	}
	body := `{"movies":[` + strings.Join(rows, ",") + `],"tv":[],"anime":[]}`
	sections, err := decodeDiscoveryFeed([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if len(sections) != 3 || sections[0].Type != "movie" || sections[1].Type != "show" || sections[2].Type != "anime" {
		t.Fatalf("section order = %#v", sections)
	}
	if sections[0].Items == nil || sections[1].Items == nil || sections[2].Items == nil || len(sections[0].Items) != discoveryCandidateLimit {
		t.Fatalf("bounded/non-null sections = %#v", sections)
	}
	first := sections[0].Items[0]
	if first.ID != "1" || first.Type != "movie" || first.Year == nil || *first.Year != 2024 || first.Poster == nil || *first.Poster != "https://simkl.in/posters/18/abc123_m.jpg" || first.URL != "https://simkl.com/movies/1/movie" {
		t.Fatalf("mapped item = %#v", first)
	}
	if first.genres == nil || len(*first.genres) != 1 || (*first.genres)[0] != "Drama" || first.runtimeMinutes == nil || *first.runtimeMinutes != 105 {
		t.Fatalf("mapped SIMKL facts = %#v", first)
	}
	if got := len(discoveryPresentation(discoveryResponse{Sections: sections}).Sections[0].Items); got != discoverySectionLimit {
		t.Fatalf("presented section count = %d, want %d", got, discoverySectionLimit)
	}
}

func TestDiscoveryMetadataMalformedOrUnknownFailsClosedWithoutDroppingItem(t *testing.T) {
	for _, raw := range []string{`null`, `0`, `""`, `"0m"`, `"1h 60m"`, `"99h"`, `"999999999999999999999999h"`, `"about 90 minutes"`} {
		t.Run(raw, func(t *testing.T) {
			item := mapDiscoveryItems("movie", "movies", []discoveryFeedItem{{
				Title: "Still available", URL: "/movies/9/title", IDs: discoveryFeedItemIDs(9), Runtime: json.RawMessage(raw), Genres: json.RawMessage(`{"not":"an array"}`),
			}})
			if len(item) != 1 || item[0].runtimeMinutes != nil || item[0].genres != nil {
				t.Fatalf("malformed metadata changed candidate or became known: %#v", item)
			}
		})
	}
}

func TestDiscoveryPresentationKeepsJSONPlainAndDoesNotShareMetadata(t *testing.T) {
	minutes := 25
	genres := []string{"Drama"}
	original := discoveryResponse{Sections: []discoverySection{{Type: "movie", Items: []discoveryItem{{ID: "1", Type: "movie", Title: "Title", genres: &genres, runtimeMinutes: &minutes}}}}}
	presented := discoveryPresentation(original)
	(*presented.Sections[0].Items[0].genres)[0] = "Changed"
	*presented.Sections[0].Items[0].runtimeMinutes = 30
	if (*original.Sections[0].Items[0].genres)[0] != "Drama" || *original.Sections[0].Items[0].runtimeMinutes != 25 {
		t.Fatal("presentation shares mutable metadata with cached snapshot")
	}
	body, err := json.Marshal(presented)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "genres") || strings.Contains(string(body), "runtime") || !strings.Contains(string(body), `"title":"Title"`) {
		t.Fatalf("private facts changed discovery JSON: %s", body)
	}
}

func discoveryFeedItemIDs(id int) (ids struct {
	SimklID json.RawMessage `json:"simkl_id"`
}) {
	ids.SimklID = json.RawMessage(strconv.Itoa(id))
	return ids
}

func TestDecodeDiscoveryFeedRejectsOversizedOrMalformedShape(t *testing.T) {
	tooMany := make([]discoveryFeedItem, discoveryMaxFeedItems+1)
	body, err := json.Marshal(discoveryFeed{
		TV:     []discoveryFeedItem{},
		Anime:  []discoveryFeedItem{},
		Movies: tooMany,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeDiscoveryFeed(body); err == nil {
		t.Fatal("accepted more than the feed's 100-item bound")
	}
	if _, err := decodeDiscoveryFeed([]byte(`{"movies":null,"tv":[],"anime":[]}`)); err == nil {
		t.Fatal("accepted null media section")
	}
	if _, err := decodeDiscoveryFeed([]byte(`not json`)); err == nil {
		t.Fatal("accepted malformed JSON")
	}
}

func TestDiscoveryFetchBoundsBodyAndRejectsRedirect(t *testing.T) {
	for _, test := range []struct {
		name   string
		handle http.HandlerFunc
	}{
		{name: "oversize", handle: func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
			_, _ = w.Write([]byte(strings.Repeat("x", discoveryMaxBodyBytes+1)))
		}},
		{name: "redirect", handle: func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(test.handle)
			defer server.Close()
			state := newDiscoveryState()
			state.client = &http.Client{Timeout: time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
			state.feedURL = server.URL
			h := &Handler{now: time.Now, discovery: state}
			if _, err := h.discoverySnapshot(context.Background()); err == nil {
				t.Fatal("invalid feed response accepted")
			}
		})
	}
}

func TestDiscoveryRequestIdentifiesMiloClientWithoutSendingSecrets(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if len(query) != 3 || query.Get("client_id") != "public-client-id" || query.Get("app-name") != "milo" || query.Get("app-version") != simklAppVersion {
			t.Errorf("unexpected discovery query: %#v", query)
		}
		if r.Header.Get("User-Agent") != "Milo/"+simklAppVersion || r.Header.Get("Authorization") != "" || r.Header.Get("simkl-api-key") != "" {
			t.Errorf("unexpected discovery headers: %#v", r.Header)
		}
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		_, _ = w.Write([]byte(`{"movies":[],"tv":[],"anime":[]}`))
	}))
	defer server.Close()
	state := newDiscoveryState()
	state.feedURL = server.URL
	state.client = server.Client()
	h := &Handler{now: time.Now, config: Config{ClientID: "public-client-id", ClientSecret: "must-not-be-sent"}, discovery: state}
	if _, err := h.discoverySnapshot(context.Background()); err != nil {
		t.Fatalf("discovery request failed: %v", err)
	}
}
