package anilist

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return &Client{
		endpoint:   server.URL,
		httpClient: server.Client(),
		logger:     logging.New("development"),
	}
}

func assertAniListCachedRequest(t *testing.T, fakeCache *fakeProviderCache, operation string, paramsJSON string, ttlWant time.Duration) {
	t.Helper()

	if fakeCache.fetchCalls != 1 {
		t.Fatalf("expected 1 fetch call, got %d", fakeCache.fetchCalls)
	}
	if fakeCache.lastReq.Provider != providercache.ProviderAniList {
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
	if fakeCache.lastReq.TTL != ttlWant {
		t.Fatalf("unexpected ttl: %s", fakeCache.lastReq.TTL)
	}
	if fakeCache.lastReq.StaleTTL == nil || *fakeCache.lastReq.StaleTTL != anilistCacheStaleTTL {
		t.Fatalf("unexpected stale ttl: %v", fakeCache.lastReq.StaleTTL)
	}
}

func assertQueryIncludesAdultField(t *testing.T, body string) {
	t.Helper()

	if !strings.Contains(body, "isAdult") {
		t.Fatalf("expected query to include isAdult field, body=%s", body)
	}
}

func TestCachedClient_GetAnimeByID(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		var req struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		assertQueryIncludesAdultField(t, req.Query)
		_, _ = w.Write([]byte(`{"data":{"Media":{"id":42,"title":{"romaji":"Anime 42","english":"Anime 42 EN","native":"Anime 42 JP"},"description":"desc","coverImage":{"large":"l","extraLarge":"xl","medium":"m"},"bannerImage":"banner","genres":["Action"],"episodes":12,"duration":24,"status":"RELEASING","isAdult":true,"season":"SPRING","seasonYear":2024,"studios":{"nodes":[{"name":"Studio","isAnimationStudio":true}]},"averageScore":81,"popularity":1234,"nextAiringEpisode":{"airingAt":1,"timeUntilAiring":10,"episode":2},"startDate":{"year":2024,"month":1,"day":2},"endDate":{"year":2024,"month":3,"day":4},"format":"TV","source":"MANGA"}}}`))
	})

	fakeCache := &fakeProviderCache{}
	cached := NewCachedClient(client, fakeCache, logging.New("development"))

	media, err := cached.GetAnimeByID(context.Background(), 42)
	if err != nil {
		t.Fatalf("GetAnimeByID returned error: %v", err)
	}
	if media.ID != 42 || media.Title.Romaji != "Anime 42" || !media.IsAdult {
		t.Fatalf("media = %+v", media)
	}
	assertAniListCachedRequest(t, fakeCache, "anime.detail", `{"id":42}`, TTLAnimeMetadata)
}

func TestCachedClient_SearchAnime(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		assertQueryIncludesAdultField(t, req.Query)
		_, _ = w.Write([]byte(`{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":20},"media":[{"id":7,"title":{"romaji":"Search Result","english":"Search Result","native":"Search Result"},"description":"desc","coverImage":{"large":"l","extraLarge":"xl"},"bannerImage":"banner","genres":["Drama"],"episodes":24,"status":"FINISHED","isAdult":false,"season":"WINTER","seasonYear":2020,"averageScore":91,"popularity":100,"nextAiringEpisode":{"airingAt":1,"episode":1}}]}}}`))
	})

	fakeCache := &fakeProviderCache{}
	cached := NewCachedClient(client, fakeCache, logging.New("development"))

	page, err := cached.SearchAnime(context.Background(), "search term", 2, 15)
	if err != nil {
		t.Fatalf("SearchAnime returned error: %v", err)
	}
	if len(page.Media) != 1 || page.Media[0].ID != 7 || page.Media[0].Title.Romaji != "Search Result" {
		t.Fatalf("page = %+v", page)
	}
	assertAniListCachedRequest(t, fakeCache, "anime.search", `{"query":"search term","page":2,"per_page":15,"adult_policy":"allow"}`, TTLSearchResults)
}

func TestCachedClient_GetPopularAnime(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		assertQueryIncludesAdultField(t, req.Query)
		_, _ = w.Write([]byte(`{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":20},"media":[{"id":9,"title":{"romaji":"Popular","english":"Popular","native":"Popular"},"description":"desc","coverImage":{"large":"l","extraLarge":"xl"},"bannerImage":"banner","genres":["Comedy"],"episodes":12,"status":"RELEASING","isAdult":false,"season":"SUMMER","seasonYear":2025,"averageScore":88,"popularity":500,"nextAiringEpisode":{"airingAt":1,"episode":3}}]}}}`))
	})

	fakeCache := &fakeProviderCache{}
	cached := NewCachedClient(client, fakeCache, logging.New("development"))

	page, err := cached.GetPopularAnime(context.Background(), 1, 20)
	if err != nil {
		t.Fatalf("GetPopularAnime returned error: %v", err)
	}
	if len(page.Media) != 1 || page.Media[0].ID != 9 || page.Media[0].Title.Romaji != "Popular" {
		t.Fatalf("page = %+v", page)
	}
	assertAniListCachedRequest(t, fakeCache, "anime.popular", `{"page":1,"per_page":20,"adult_policy":"allow"}`, TTLPopularAnime)
}

func TestCachedClient_GetSeasonalAnime(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		assertQueryIncludesAdultField(t, req.Query)
		_, _ = w.Write([]byte(`{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":20},"media":[{"id":11,"title":{"romaji":"Seasonal","english":"Seasonal","native":"Seasonal"},"description":"desc","coverImage":{"large":"l","extraLarge":"xl"},"bannerImage":"banner","genres":["Adventure"],"episodes":12,"status":"RELEASING","isAdult":true,"season":"FALL","seasonYear":2025,"averageScore":80,"popularity":400,"nextAiringEpisode":{"airingAt":1,"episode":4}}]}}}`))
	})

	fakeCache := &fakeProviderCache{}
	cached := NewCachedClient(client, fakeCache, logging.New("development"))

	page, err := cached.GetSeasonalAnime(context.Background(), 2025, SeasonFall, 3, 25)
	if err != nil {
		t.Fatalf("GetSeasonalAnime returned error: %v", err)
	}
	if len(page.Media) != 1 || page.Media[0].ID != 11 || !page.Media[0].IsAdult {
		t.Fatalf("page = %+v", page)
	}
	assertAniListCachedRequest(t, fakeCache, "anime.seasonal", `{"year":2025,"season":"FALL","page":3,"per_page":25,"adult_policy":"allow"}`, TTLSeasonalAnime)
}

func TestCachedClient_GetTrendingAnime(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		assertQueryIncludesAdultField(t, req.Query)
		_, _ = w.Write([]byte(`{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":20},"media":[{"id":13,"title":{"romaji":"Trending","english":"Trending","native":"Trending"},"description":"desc","coverImage":{"large":"l","extraLarge":"xl"},"bannerImage":"banner","genres":["Sci-Fi"],"episodes":12,"status":"RELEASING","isAdult":false,"season":"SPRING","seasonYear":2026,"averageScore":83,"popularity":999,"nextAiringEpisode":{"airingAt":1,"episode":5}}]}}}`))
	})

	fakeCache := &fakeProviderCache{}
	cached := NewCachedClient(client, fakeCache, logging.New("development"))

	page, err := cached.GetTrendingAnime(context.Background(), 4, 30)
	if err != nil {
		t.Fatalf("GetTrendingAnime returned error: %v", err)
	}
	if len(page.Media) != 1 || page.Media[0].ID != 13 || page.Media[0].Title.Romaji != "Trending" {
		t.Fatalf("page = %+v", page)
	}
	assertAniListCachedRequest(t, fakeCache, "anime.trending", `{"page":4,"per_page":30,"adult_policy":"allow"}`, TTLTrendingAnime)
}
