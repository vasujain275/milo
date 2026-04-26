package tmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/providercache"
)

type fakeProviderCache struct {
	lastReq    providercache.Request
	fetchCalls int
}

func (f *fakeProviderCache) GetOrFetch(ctx context.Context, req providercache.Request, fetch func(context.Context) (any, error)) (json.RawMessage, error) {
	f.lastReq = req
	f.fetchCalls++

	value, err := fetch(ctx)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}

	return json.RawMessage(data), nil
}

type rewriteTransport struct {
	target *url.URL
}

func (rt rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = rt.target.Scheme
	clone.URL.Host = rt.target.Host
	clone.Host = rt.target.Host
	return http.DefaultTransport.RoundTrip(clone)
}

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	parsedURL, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}

	return &Client{
		apiKey: "test-api-key",
		httpClient: &http.Client{
			Transport: rewriteTransport{target: parsedURL},
		},
		logger: logging.New("development"),
	}
}

func assertCachedRequest(t *testing.T, fakeCache *fakeProviderCache, operation string, paramsJSON string, ttlWant string) {
	t.Helper()

	if fakeCache.fetchCalls != 1 {
		t.Fatalf("expected 1 fetch call, got %d", fakeCache.fetchCalls)
	}
	if fakeCache.lastReq.Provider != providercache.ProviderTMDB {
		t.Fatalf("unexpected provider: %s", fakeCache.lastReq.Provider)
	}
	if fakeCache.lastReq.Operation != operation {
		t.Fatalf("unexpected operation: %s", fakeCache.lastReq.Operation)
	}
	gotParams, err := json.Marshal(fakeCache.lastReq.Params)
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	if string(gotParams) != paramsJSON {
		t.Fatalf("unexpected params: %s", string(gotParams))
	}
	if ttlWant == "discover" && fakeCache.lastReq.TTL != TTLDiscoverResults {
		t.Fatalf("unexpected ttl: %s", fakeCache.lastReq.TTL)
	}
	if ttlWant == "detail" && fakeCache.lastReq.TTL != TTLTitleMetadata {
		t.Fatalf("unexpected ttl: %s", fakeCache.lastReq.TTL)
	}
	if fakeCache.lastReq.StaleTTL == nil || *fakeCache.lastReq.StaleTTL != tmdbCacheStaleTTL {
		t.Fatalf("unexpected stale ttl: %v", fakeCache.lastReq.StaleTTL)
	}
}

func TestCachedClientGetPopularMoviesByGenre(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/3/discover/movie" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("with_genres"); got != "28" {
			t.Fatalf("unexpected with_genres: %s", got)
		}
		_, _ = w.Write([]byte(`{"results":[{"id":1,"title":"Movie One","poster_path":"/poster.jpg","release_date":"2024-01-01"}],"page":1,"total_results":1}`))
	})

	fakeCache := &fakeProviderCache{}
	cached := NewCachedClient(client, fakeCache, logging.New("development"))

	movies, err := cached.GetPopularMoviesByGenre(context.Background(), 28)
	if err != nil {
		t.Fatalf("GetPopularMoviesByGenre returned error: %v", err)
	}
	if len(movies) != 1 || movies[0].Title != "Movie One" {
		t.Fatalf("movies = %+v", movies)
	}
	assertCachedRequest(t, fakeCache, "discover.movie.by_genre", `{"genre_id":28}`, "discover")
}

func TestCachedClientGetPopularTVShowsByGenre(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/3/discover/tv" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("with_genres"); got != "16" {
			t.Fatalf("unexpected with_genres: %s", got)
		}
		_, _ = w.Write([]byte(`{"results":[{"id":101,"name":"Cache Show","poster_path":"/show.jpg","first_air_date":"2024-01-01"}],"page":1,"total_results":1}`))
	})

	fakeCache := &fakeProviderCache{}
	cached := NewCachedClient(client, fakeCache, logging.New("development"))

	shows, err := cached.GetPopularTVShowsByGenre(context.Background(), 16)
	if err != nil {
		t.Fatalf("GetPopularTVShowsByGenre returned error: %v", err)
	}
	if len(shows) != 1 || shows[0].Name != "Cache Show" {
		t.Fatalf("shows = %+v", shows)
	}
	assertCachedRequest(t, fakeCache, "discover.tv.by_genre", `{"genre_id":16}`, "discover")
}

func TestCachedClientGetPopularAnime(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/3/discover/tv" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("with_genres"); got != "16" {
			t.Fatalf("unexpected with_genres: %s", got)
		}
		if got := r.URL.Query().Get("with_keywords"); got != "210024" {
			t.Fatalf("unexpected with_keywords: %s", got)
		}
		_, _ = w.Write([]byte(`{"results":[{"id":202,"name":"Anime Hit","poster_path":"/anime.jpg","first_air_date":"2024-02-02"}],"page":1,"total_results":1}`))
	})

	fakeCache := &fakeProviderCache{}
	cached := NewCachedClient(client, fakeCache, logging.New("development"))

	shows, err := cached.GetPopularAnime(context.Background())
	if err != nil {
		t.Fatalf("GetPopularAnime returned error: %v", err)
	}
	if len(shows) != 1 || shows[0].Name != "Anime Hit" {
		t.Fatalf("shows = %+v", shows)
	}
	assertCachedRequest(t, fakeCache, "discover.tv.anime", `{}`, "discover")
}

func TestCachedClientGetMovieByID(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/3/movie/42" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":42,"title":"The Answer","overview":"Everything","poster_path":"/poster.jpg","backdrop_path":"/backdrop.jpg","release_date":"2024-01-01","genres":[{"id":1,"name":"Drama"}],"runtime":123,"status":"Released","vote_average":8.4,"popularity":99.1}`))
	})

	fakeCache := &fakeProviderCache{}
	cached := NewCachedClient(client, fakeCache, logging.New("development"))

	movie, err := cached.GetMovieByID(context.Background(), 42)
	if err != nil {
		t.Fatalf("GetMovieByID returned error: %v", err)
	}
	if movie.ID != 42 || movie.Title != "The Answer" {
		t.Fatalf("movie = %+v", movie)
	}
	assertCachedRequest(t, fakeCache, "movie.detail", `{"id":42}`, "detail")
}

func TestCachedClientGetTVShowByID(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/3/tv/77" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":77,"name":"Detail Show","overview":"overview","poster_path":"/detail.jpg","backdrop_path":"/backdrop.jpg","first_air_date":"2024-03-03","genres":[{"id":18,"name":"Drama"}],"episode_run_time":[45],"status":"Returning Series","number_of_seasons":2,"number_of_episodes":20,"vote_average":8.5,"popularity":99.1}`))
	})

	fakeCache := &fakeProviderCache{}
	cached := NewCachedClient(client, fakeCache, logging.New("development"))

	show, err := cached.GetTVShowByID(context.Background(), 77)
	if err != nil {
		t.Fatalf("GetTVShowByID returned error: %v", err)
	}
	if show.ID != 77 || show.Name != "Detail Show" {
		t.Fatalf("show = %+v", show)
	}
	assertCachedRequest(t, fakeCache, "tv.detail", `{"id":77}`, "detail")
}
