package tmdb

import (
	"context"
	"net/http"
	"testing"
)

func TestClientSearchGetTitleWatchProvidersReferenceData(t *testing.T) {
	t.Run("search multi", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/3/search/multi" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			if got := r.URL.Query().Get("query"); got != "star" {
				t.Fatalf("unexpected query: %s", got)
			}
			if got := r.URL.Query().Get("page"); got != "2" {
				t.Fatalf("unexpected page: %s", got)
			}
			if got := r.URL.Query().Get("language"); got != "en-US" {
				t.Fatalf("unexpected language: %s", got)
			}
			if got := r.URL.Query().Get("include_adult"); got != "false" {
				t.Fatalf("unexpected include_adult: %s", got)
			}
			if got := r.URL.Query().Get("year"); got != "2024" {
				t.Fatalf("unexpected year: %s", got)
			}
			_, _ = w.Write([]byte(`{"page":2,"results":[{"media_type":"movie","id":1,"title":"Star One","overview":"A title","poster_path":"/poster.jpg","backdrop_path":"/backdrop.jpg","release_date":"2024-01-01","popularity":99.1,"vote_average":8.8,"genre_ids":[1,2]}],"total_pages":3,"total_results":30}`))
		})

		resp, err := client.Search(context.Background(), SearchRequest{Query: "star", MediaType: MediaTypeMulti, Page: 2, Year: intPtr(2024)})
		if err != nil {
			t.Fatalf("Search returned error: %v", err)
		}
		if resp.Page != 2 || len(resp.Results) != 1 || resp.Results[0].MediaType != MediaTypeMovie {
			t.Fatalf("resp = %+v", resp)
		}
	})

	t.Run("title with append", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/3/movie/42" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			if got := r.URL.Query().Get("append_to_response"); got != "credits,videos" {
				t.Fatalf("unexpected append_to_response: %s", got)
			}
			if got := r.URL.Query().Get("language"); got != "en-US" {
				t.Fatalf("unexpected language: %s", got)
			}
			if got := r.URL.Query().Get("region"); got != "US" {
				t.Fatalf("unexpected region: %s", got)
			}
			_, _ = w.Write([]byte(`{"id":42,"title":"The Answer","overview":"Everything","poster_path":"/poster.jpg","backdrop_path":"/backdrop.jpg","release_date":"2024-01-01","genres":[{"id":1,"name":"Drama"}],"runtime":123,"status":"Released","vote_average":8.4,"popularity":99.1,"credits":{"cast":[{"id":7,"name":"Actor","character":"Lead"}],"crew":[{"id":8,"name":"Director","job":"Director"}]},"videos":{"results":[{"id":"vid1","key":"abc","name":"Trailer","site":"YouTube","type":"Trailer","official":true}]},"images":{"posters":[{"file_path":"/img.jpg","height":100,"width":200}]},"external_ids":{"imdb_id":"tt123"}}`))
		})

		details, err := client.GetTitle(context.Background(), TitleRequest{MediaType: MediaTypeMovie, ID: 42, Region: "US", Include: []string{"videos", "credits"}})
		if err != nil {
			t.Fatalf("GetTitle returned error: %v", err)
		}
		if details.ID != 42 || details.Title != "The Answer" || details.Credits == nil || len(details.Credits.Cast) != 1 {
			t.Fatalf("details = %+v", details)
		}
	})

	t.Run("watch providers", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/3/tv/77/watch/providers" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			if got := r.URL.Query().Get("region"); got != "US" {
				t.Fatalf("unexpected region: %s", got)
			}
			_, _ = w.Write([]byte(`{"id":77,"results":{"US":{"link":"https://example.com","flatrate":[{"provider_id":1,"provider_name":"Stream One","logo_path":"/logo.png","display_priority":1}]}}}`))
		})

		resp, err := client.GetWatchProviders(context.Background(), WatchProviderRequest{MediaType: MediaTypeTV, ID: 77, Region: "US"})
		if err != nil {
			t.Fatalf("GetWatchProviders returned error: %v", err)
		}
		if resp.ID != 77 || resp.Results["US"].Link == "" || len(resp.Results["US"].Flatrate) != 1 {
			t.Fatalf("resp = %+v", resp)
		}
	})

	t.Run("reference genres and configuration", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/3/genre/movie/list":
				if got := r.URL.Query().Get("language"); got != "en-US" {
					t.Fatalf("unexpected language: %s", got)
				}
				_, _ = w.Write([]byte(`{"genres":[{"id":1,"name":"Drama"}]}`))
			case "/3/configuration":
				_, _ = w.Write([]byte(`{"images":{"base_url":"https://image.tmdb.org/t/p/","secure_base_url":"https://image.tmdb.org/t/p/","poster_sizes":["w92"]},"change_keys":["title"]}`))
			default:
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
		})

		genres, err := client.GetReferenceData(context.Background(), ReferenceRequest{Kind: referenceGenres, MediaType: MediaTypeMovie})
		if err != nil {
			t.Fatalf("GetReferenceData genres returned error: %v", err)
		}
		if len(genres.Genres) != 1 || genres.Genres[0].Name != "Drama" {
			t.Fatalf("genres = %+v", genres)
		}

		config, err := client.GetReferenceData(context.Background(), ReferenceRequest{Kind: referenceConfiguration})
		if err != nil {
			t.Fatalf("GetReferenceData configuration returned error: %v", err)
		}
		if config.Images == nil || config.Images.BaseURL == "" || len(config.ChangeKeys) != 1 {
			t.Fatalf("config = %+v", config)
		}
	})
}

func intPtr(v int) *int { return &v }
