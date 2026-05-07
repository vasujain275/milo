package websearch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTavilyClientSearch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Method; got != http.MethodPost {
			t.Fatalf("method = %q, want POST", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer key-1" {
			t.Fatalf("authorization header = %q, want Bearer key-1", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("content-type = %q, want application/json", got)
		}
		if got := r.URL.Path; got != "/search" {
			t.Fatalf("path = %q, want /search", got)
		}
		var req tavilySearchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.Query != "latest anime news" {
			t.Fatalf("query = %q", req.Query)
		}
		if req.MaxResults != 2 {
			t.Fatalf("max_results = %d, want 2", req.MaxResults)
		}
		if req.SearchDepth != "basic" {
			t.Fatalf("search_depth = %q, want basic", req.SearchDepth)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"title":"One","url":"https://one.example","content":"First"},{"title":"Two","url":"https://two.example","content":"Second"},{"title":"Three","url":"https://three.example","content":"Third"}]}`))
	}))
	defer server.Close()

	client := NewTavilyClient("key-1")
	client.baseURL = server.URL

	results, err := client.Search(context.Background(), SearchRequest{Query: " latest anime news ", Limit: 2})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2", len(results))
	}
	if results[0].Title != "One" || results[0].URL != "https://one.example" || results[0].Snippet != "First" || results[0].Source != "tavily" {
		t.Fatalf("results[0] = %+v", results[0])
	}
}

func TestTavilyClientSearchRequiresKey(t *testing.T) {
	_, err := NewTavilyClient("").Search(context.Background(), SearchRequest{Query: "news"})
	if err == nil || !strings.Contains(err.Error(), "API key") {
		t.Fatalf("Search() error = %v, want API key error", err)
	}
}
