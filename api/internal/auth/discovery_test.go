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
	for id := 1; id <= 15; id++ {
		rows = append(rows, `{"title":"Movie `+strconv.Itoa(id)+`","year":2024,"poster":"18/abc123","url":"/movies/`+strconv.Itoa(id)+`/movie","ids":{"simkl_id":`+strconv.Itoa(id)+`}}`)
	}
	body := `{"movies":[` + strings.Join(rows, ",") + `],"tv":[],"anime":[]}`
	sections, err := decodeDiscoveryFeed([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if len(sections) != 3 || sections[0].Type != "movie" || sections[1].Type != "show" || sections[2].Type != "anime" {
		t.Fatalf("section order = %#v", sections)
	}
	if sections[0].Items == nil || sections[1].Items == nil || sections[2].Items == nil || len(sections[0].Items) != 12 {
		t.Fatalf("bounded/non-null sections = %#v", sections)
	}
	first := sections[0].Items[0]
	if first.ID != "1" || first.Type != "movie" || first.Year == nil || *first.Year != 2024 || first.Poster == nil || *first.Poster != "https://simkl.in/posters/18/abc123_m.jpg" || first.URL != "https://simkl.com/movies/1/movie" {
		t.Fatalf("mapped item = %#v", first)
	}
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
