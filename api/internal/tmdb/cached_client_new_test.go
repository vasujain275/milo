package tmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/vasujain275/milo/internal/logging"
)

func assertCachedRequestExact(t *testing.T, fakeCache *fakeProviderCache, operation string, paramsJSON string, ttl time.Duration) {
	t.Helper()

	if fakeCache.fetchCalls != 1 {
		t.Fatalf("expected 1 fetch call, got %d", fakeCache.fetchCalls)
	}
	if fakeCache.lastReq.Operation != operation {
		t.Fatalf("unexpected operation: %s", fakeCache.lastReq.Operation)
	}
	if fakeCache.lastReq.Provider != "tmdb" {
		t.Fatalf("unexpected provider: %s", fakeCache.lastReq.Provider)
	}
	if fakeCache.lastReq.TTL != ttl {
		t.Fatalf("unexpected ttl: %s", fakeCache.lastReq.TTL)
	}
	if fakeCache.lastReq.StaleTTL == nil || *fakeCache.lastReq.StaleTTL != tmdbCacheStaleTTL {
		t.Fatalf("unexpected stale ttl: %v", fakeCache.lastReq.StaleTTL)
	}
	gotParams, err := json.Marshal(fakeCache.lastReq.Params)
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	if string(gotParams) != paramsJSON {
		t.Fatalf("unexpected params: %s", string(gotParams))
	}
}

func TestCachedClientNewMethods(t *testing.T) {
	server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/3/search/multi":
			_, _ = w.Write([]byte(`{"page":2,"results":[{"media_type":"movie","id":1,"title":"Star One","overview":"A title","poster_path":"/poster.jpg"}],"total_pages":3,"total_results":30}`))
		case "/3/movie/42":
			_, _ = w.Write([]byte(`{"id":42,"title":"The Answer","overview":"Everything","poster_path":"/poster.jpg","backdrop_path":"/backdrop.jpg","release_date":"2024-01-01","genres":[{"id":1,"name":"Drama"}],"runtime":123,"status":"Released","vote_average":8.4,"popularity":99.1,"credits":{"cast":[{"id":7,"name":"Actor","character":"Lead"}]}}`))
		case "/3/person/9":
			_, _ = w.Write([]byte(`{"id":9,"name":"Person Nine","known_for_department":"Acting","profile_path":"/person.jpg","popularity":11.1}`))
		case "/3/find/tt123":
			_, _ = w.Write([]byte(`{"movie_results":[{"id":42,"title":"The Answer","media_type":"movie"}],"tv_results":[],"person_results":[]}`))
		case "/3/tv/77/watch/providers":
			_, _ = w.Write([]byte(`{"id":77,"results":{"US":{"link":"https://example.com","flatrate":[{"provider_id":1,"provider_name":"Stream One"}]}}}`))
		case "/3/movie/42/recommendations":
			_, _ = w.Write([]byte(`{"page":1,"results":[{"id":11,"title":"More Like This"}],"total_pages":1,"total_results":1}`))
		case "/3/discover/tv":
			_, _ = w.Write([]byte(`{"page":1,"results":[{"id":55,"name":"Discovery"}],"total_pages":1,"total_results":1}`))
		case "/3/genre/movie/list":
			_, _ = w.Write([]byte(`{"genres":[{"id":1,"name":"Drama"}]}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	})

	t.Run("search", func(t *testing.T) {
		fakeCache := &fakeProviderCache{}
		cached := NewCachedClient(server, fakeCache, logging.New("development"))
		resp, err := cached.Search(context.Background(), SearchRequest{Query: "star", MediaType: MediaTypeMulti, Page: 2})
		if err != nil {
			t.Fatalf("Search returned error: %v", err)
		}
		if resp.Page != 2 || len(resp.Results) != 1 || resp.Results[0].Title != "Star One" {
			t.Fatalf("resp = %+v", resp)
		}
		assertCachedRequestExact(t, fakeCache, "search", `{"query":"star","media_type":"multi","page":2,"language":"en-US","include_adult":false}`, TTLSearchResults)
	})

	t.Run("title.detail", func(t *testing.T) {
		fakeCache := &fakeProviderCache{}
		cached := NewCachedClient(server, fakeCache, logging.New("development"))
		resp, err := cached.GetTitle(context.Background(), TitleRequest{MediaType: MediaTypeMovie, ID: 42, Region: "US", Include: []string{"videos", "credits"}})
		if err != nil {
			t.Fatalf("GetTitle returned error: %v", err)
		}
		if resp.ID != 42 || resp.Title != "The Answer" || resp.Credits == nil || len(resp.Credits.Cast) != 1 {
			t.Fatalf("resp = %+v", resp)
		}
		assertCachedRequestExact(t, fakeCache, "title.detail", `{"media_type":"movie","id":42,"language":"en-US","region":"US","include":["credits","videos"]}`, TTLTitleMetadata)
	})

	t.Run("person.detail", func(t *testing.T) {
		fakeCache := &fakeProviderCache{}
		cached := NewCachedClient(server, fakeCache, logging.New("development"))
		resp, err := cached.GetPerson(context.Background(), PersonRequest{ID: 9})
		if err != nil {
			t.Fatalf("GetPerson returned error: %v", err)
		}
		if resp.ID != 9 || resp.Name != "Person Nine" {
			t.Fatalf("resp = %+v", resp)
		}
		assertCachedRequestExact(t, fakeCache, "person.detail", `{"id":9,"language":"en-US"}`, TTLPersonMetadata)
	})

	t.Run("find.external_id", func(t *testing.T) {
		fakeCache := &fakeProviderCache{}
		cached := NewCachedClient(server, fakeCache, logging.New("development"))
		resp, err := cached.FindExternalID(context.Background(), ExternalIDRequest{ExternalID: "tt123", ExternalSource: "imdb_id"})
		if err != nil {
			t.Fatalf("FindExternalID returned error: %v", err)
		}
		if len(resp.MovieResults) != 1 || resp.MovieResults[0].ID != 42 {
			t.Fatalf("resp = %+v", resp)
		}
		assertCachedRequestExact(t, fakeCache, "find.external_id", `{"external_id":"tt123","external_source":"imdb_id","language":"en-US"}`, TTLExternalIDLookup)
	})

	t.Run("watch_providers", func(t *testing.T) {
		fakeCache := &fakeProviderCache{}
		cached := NewCachedClient(server, fakeCache, logging.New("development"))
		resp, err := cached.GetWatchProviders(context.Background(), WatchProviderRequest{MediaType: MediaTypeTV, ID: 77, Region: "US"})
		if err != nil {
			t.Fatalf("GetWatchProviders returned error: %v", err)
		}
		if resp.ID != 77 || resp.Results["US"].Link == "" {
			t.Fatalf("resp = %+v", resp)
		}
		assertCachedRequestExact(t, fakeCache, "watch_providers", `{"media_type":"tv","id":77,"region":"US"}`, TTLWatchProviders)
	})

	t.Run("related_titles", func(t *testing.T) {
		fakeCache := &fakeProviderCache{}
		cached := NewCachedClient(server, fakeCache, logging.New("development"))
		resp, err := cached.GetRelatedTitles(context.Background(), RelatedRequest{MediaType: MediaTypeMovie, ID: 42, Relation: relatedRecommendations, Page: 2})
		if err != nil {
			t.Fatalf("GetRelatedTitles returned error: %v", err)
		}
		if resp.Page != 1 || len(resp.Results) != 1 || resp.Results[0].Title != "More Like This" {
			t.Fatalf("resp = %+v", resp)
		}
		assertCachedRequestExact(t, fakeCache, "related_titles", `{"media_type":"movie","id":42,"relation":"recommendations","language":"en-US","page":2}`, TTLRelatedTitles)
	})

	t.Run("discover.titles", func(t *testing.T) {
		fakeCache := &fakeProviderCache{}
		cached := NewCachedClient(server, fakeCache, logging.New("development"))
		resp, err := cached.DiscoverTitles(context.Background(), DiscoverRequest{MediaType: MediaTypeTV, WithGenres: []int{18, 16}, WithPeople: []int{7}, WithKeywords: []int{2}})
		if err != nil {
			t.Fatalf("DiscoverTitles returned error: %v", err)
		}
		if resp.Page != 1 || len(resp.Results) != 1 || resp.Results[0].Name != "Discovery" {
			t.Fatalf("resp = %+v", resp)
		}
		assertCachedRequestExact(t, fakeCache, "discover.titles", `{"media_type":"tv","page":1,"language":"en-US","region":"","sort_by":"popularity.desc","include_adult":false,"with_genres":[16,18],"with_people":[7],"with_keywords":[2]}`, TTLDiscoverTitles)
	})

	t.Run("reference_data", func(t *testing.T) {
		fakeCache := &fakeProviderCache{}
		cached := NewCachedClient(server, fakeCache, logging.New("development"))
		resp, err := cached.GetReferenceData(context.Background(), ReferenceRequest{Kind: referenceGenres, MediaType: MediaTypeMovie})
		if err != nil {
			t.Fatalf("GetReferenceData returned error: %v", err)
		}
		if len(resp.Genres) != 1 || resp.Genres[0].Name != "Drama" {
			t.Fatalf("resp = %+v", resp)
		}
		assertCachedRequestExact(t, fakeCache, "reference_data", `{"kind":"genres","media_type":"movie","language":"en-US"}`, TTLReferenceData)
	})
}
