package websearch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBraveClientSearch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Subscription-Token"); got != "key-1" {
			t.Fatalf("token header = %q, want key-1", got)
		}
		if got := r.URL.Path; got != "/web/search" {
			t.Fatalf("path = %q, want /web/search", got)
		}
		if got := r.URL.Query().Get("q"); got != "latest anime news" {
			t.Fatalf("q = %q", got)
		}
		if got := r.URL.Query().Get("count"); got != "2" {
			t.Fatalf("count = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"web":{"results":[{"title":"One","url":"https://one.example","description":"First"},{"title":"Two","url":"https://two.example","description":"Second"},{"title":"Three","url":"https://three.example","description":"Third"}]}}`))
	}))
	defer server.Close()

	client := NewBraveClient("key-1")
	client.baseURL = server.URL

	results, err := client.Search(context.Background(), SearchRequest{Query: " latest anime news ", Limit: 2})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2", len(results))
	}
	if results[0].Title != "One" || results[0].URL != "https://one.example" || results[0].Snippet != "First" || results[0].Source != "brave" {
		t.Fatalf("results[0] = %+v", results[0])
	}
}

func TestBraveClientSearchRequiresKey(t *testing.T) {
	_, err := NewBraveClient("").Search(context.Background(), SearchRequest{Query: "news"})
	if err == nil || !strings.Contains(err.Error(), "API key") {
		t.Fatalf("Search() error = %v, want API key error", err)
	}
}
