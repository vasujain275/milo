package anilist

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vasujain275/milo/internal/logging"
)

func TestClient_SearchMedia(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if !strings.Contains(req.Query, "isAdult") {
			t.Fatalf("expected media query to include isAdult field")
		}
		if got := req.Variables["type"]; got != MediaTypeAnime {
			t.Fatalf("unexpected type var: %v", got)
		}
		if got := req.Variables["query"]; got != "hero" {
			t.Fatalf("unexpected query var: %v", got)
		}
		_, _ = w.Write([]byte(`{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":10},"media":[{"id":101,"title":{"romaji":"Hero Show","english":"Hero Show","native":"Hero Show"},"description":"desc","coverImage":{"large":"l","extraLarge":"xl","medium":"m"},"bannerImage":"banner","genres":["Action"],"status":"RELEASING","isAdult":true,"popularity":123}]}}}`))
	}))
	defer server.Close()

	client := &Client{endpoint: server.URL, httpClient: server.Client(), logger: logging.New("development")}
	page, err := client.SearchMedia(t.Context(), MediaSearchRequest{Type: MediaTypeAnime, Query: "hero", Page: 1, PerPage: 10})
	if err != nil {
		t.Fatalf("SearchMedia returned error: %v", err)
	}
	if len(page.Media) != 1 || page.Media[0].ID != 101 || !page.Media[0].IsAdult {
		t.Fatalf("page = %+v", page)
	}
}

func TestClient_GetCharacter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if !strings.Contains(req.Query, "Character(id:") {
			t.Fatalf("expected character query")
		}
		if got := req.Variables["id"]; got != float64(55) {
			t.Fatalf("unexpected id var: %v", got)
		}
		_, _ = w.Write([]byte(`{"data":{"Character":{"id":55,"name":{"first":"","middle":"","last":"","full":"Character 55","native":"Character 55 JP","userPreferred":"Character 55"},"image":{"large":"large","medium":"medium"},"description":"char desc","gender":"Female","age":"18","favourites":7,"siteUrl":"https://anilist.co/character/55"}}}`))
	}))
	defer server.Close()

	client := &Client{endpoint: server.URL, httpClient: server.Client(), logger: logging.New("development")}
	character, err := client.GetCharacter(t.Context(), CharacterRequest{ID: 55})
	if err != nil {
		t.Fatalf("GetCharacter returned error: %v", err)
	}
	if character.ID != 55 || character.Name.Full != "Character 55" {
		t.Fatalf("character = %+v", character)
	}
}

func TestClient_MediaRequestsOmitEmptyEnumVars(t *testing.T) {
	tests := []struct {
		name     string
		call     func(*Client) error
		wantKeys map[string]any
		wantOmit []string
		response string
	}{
		{
			name: "search media omits empty enum vars",
			call: func(c *Client) error {
				_, err := c.SearchMedia(t.Context(), MediaSearchRequest{Type: MediaTypeAnime, Query: "hero", Page: 1, PerPage: 10})
				return err
			},
			wantKeys: map[string]any{
				"type":  MediaTypeAnime,
				"query": "hero",
			},
			wantOmit: []string{"format", "status", "season"},
			response: `{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":10},"media":[]}}}`,
		},
		{
			name: "search media keeps enum vars when set",
			call: func(c *Client) error {
				_, err := c.SearchMedia(t.Context(), MediaSearchRequest{Type: MediaTypeAnime, Query: "hero", Page: 1, PerPage: 10, Format: "TV", Status: StatusReleasing, Season: SeasonSpring})
				return err
			},
			wantKeys: map[string]any{
				"format": "TV",
				"status": StatusReleasing,
				"season": SeasonSpring,
			},
			response: `{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":10},"media":[]}}}`,
		},
		{
			name: "browse media omits empty enum vars",
			call: func(c *Client) error {
				_, err := c.BrowseMedia(t.Context(), BrowseRequest{Type: MediaTypeAnime, Kind: BrowsePopular, Page: 1, PerPage: 20})
				return err
			},
			wantKeys: map[string]any{
				"type": MediaTypeAnime,
			},
			wantOmit: []string{"format", "status", "season"},
			response: `{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":20},"media":[]}}}`,
		},
		{
			name: "browse media keeps enum vars when set",
			call: func(c *Client) error {
				_, err := c.BrowseMedia(t.Context(), BrowseRequest{Type: MediaTypeAnime, Kind: BrowseTrending, Page: 1, PerPage: 20, Format: "TV", Status: StatusReleasing, Season: SeasonSpring})
				return err
			},
			wantKeys: map[string]any{
				"format": "TV",
				"status": StatusReleasing,
				"season": SeasonSpring,
			},
			response: `{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":20},"media":[]}}}`,
		},
		{
			name: "public user list omits empty status",
			call: func(c *Client) error {
				_, err := c.GetPublicUserList(t.Context(), PublicUserListRequest{Username: "vasu", Type: MediaTypeAnime, Limit: 20})
				return err
			},
			wantKeys: map[string]any{
				"username": "vasu",
				"type":     MediaTypeAnime,
			},
			wantOmit: []string{"status"},
			response: `{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":20},"mediaList":[]}}}`,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Variables map[string]any `json:"variables"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatalf("decode request: %v", err)
				}
				for key, want := range tt.wantKeys {
					if got, ok := req.Variables[key]; !ok || got != want {
						t.Fatalf("unexpected %s var: got=%v ok=%v want=%v", key, got, ok, want)
					}
				}
				for _, key := range tt.wantOmit {
					if _, ok := req.Variables[key]; ok {
						t.Fatalf("expected %s var to be omitted: %+v", key, req.Variables)
					}
				}
				_, _ = w.Write([]byte(tt.response))
			}))
			defer server.Close()

			client := &Client{endpoint: server.URL, httpClient: server.Client(), logger: logging.New("development")}
			if err := tt.call(client); err != nil {
				t.Fatalf("call returned error: %v", err)
			}
		})
	}
}
