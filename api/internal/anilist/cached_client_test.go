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

func TestCachedClient_NewOperations(t *testing.T) {
	type testCase struct {
		name      string
		call      func(context.Context, *CachedClient) (any, error)
		handler   func(http.ResponseWriter, *http.Request)
		operation string
		params    string
		ttl       time.Duration
		verify    func(*testing.T, any)
	}

	cases := []testCase{
		{
			name: "media search",
			call: func(ctx context.Context, c *CachedClient) (any, error) {
				return c.SearchMedia(ctx, MediaSearchRequest{Type: MediaTypeAnime, Query: "hero", Page: 2, PerPage: 15, Sort: []string{"POPULARITY_DESC"}})
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Query string `json:"query"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatalf("decode request: %v", err)
				}
				assertQueryIncludesAdultField(t, req.Query)
				_, _ = w.Write([]byte(`{"data":{"Page":{"pageInfo":{"total":1,"currentPage":2,"lastPage":2,"hasNextPage":false,"perPage":15},"media":[{"id":1,"title":{"romaji":"Media Search"},"description":"desc","coverImage":{"large":"l","extraLarge":"xl","medium":"m"},"bannerImage":"b","genres":["Action"],"status":"RELEASING","isAdult":true,"popularity":11}]}}}`))
			},
			operation: "media.search",
			params:    `{"type":"ANIME","query":"hero","page":2,"per_page":15,"sort":["POPULARITY_DESC"],"adult_policy":"allow"}`,
			ttl:       TTLMediaSearch,
			verify: func(t *testing.T, got any) {
				page := got.(*Page)
				if len(page.Media) != 1 || page.Media[0].ID != 1 || !page.Media[0].IsAdult {
					t.Fatalf("page = %+v", page)
				}
			},
		},
		{
			name: "media detail",
			call: func(ctx context.Context, c *CachedClient) (any, error) {
				id := 2
				return c.GetMedia(ctx, MediaRequest{Type: MediaTypeAnime, ID: &id})
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Query string `json:"query"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatalf("decode request: %v", err)
				}
				assertQueryIncludesAdultField(t, req.Query)
				_, _ = w.Write([]byte(`{"data":{"Media":{"id":2,"title":{"romaji":"Media Detail"},"description":"desc","coverImage":{"large":"l","extraLarge":"xl","medium":"m"},"bannerImage":"b","genres":["Drama"],"status":"FINISHED","isAdult":false,"popularity":22,"studios":{"nodes":[{"id":1,"name":"Studio","isAnimationStudio":true,"favourites":5,"siteUrl":"u"}]}}}}`))
			},
			operation: "media.detail",
			params:    `{"type":"ANIME","id":2,"adult_policy":"allow"}`,
			ttl:       TTLMediaDetail,
			verify: func(t *testing.T, got any) {
				media := got.(*Media)
				if media.ID != 2 || media.Title.Romaji != "Media Detail" {
					t.Fatalf("media = %+v", media)
				}
			},
		},
		{
			name: "media browse",
			call: func(ctx context.Context, c *CachedClient) (any, error) {
				return c.BrowseMedia(ctx, BrowseRequest{Type: MediaTypeAnime, Kind: BrowseTrending, Page: 1, PerPage: 20})
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Query string `json:"query"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatalf("decode request: %v", err)
				}
				assertQueryIncludesAdultField(t, req.Query)
				_, _ = w.Write([]byte(`{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":20},"media":[{"id":3,"title":{"romaji":"Browse"},"description":"desc","coverImage":{"large":"l","extraLarge":"xl","medium":"m"},"bannerImage":"b","genres":["Action"],"status":"RELEASING","isAdult":false,"popularity":33}]}}}`))
			},
			operation: "media.browse",
			params:    `{"type":"ANIME","kind":"TRENDING","page":1,"per_page":20,"sort":["TRENDING_DESC"],"adult_policy":"allow"}`,
			ttl:       TTLMediaBrowse,
			verify: func(t *testing.T, got any) {
				page := got.(*Page)
				if len(page.Media) != 1 || page.Media[0].ID != 3 {
					t.Fatalf("page = %+v", page)
				}
			},
		},
		{
			name: "character search",
			call: func(ctx context.Context, c *CachedClient) (any, error) {
				return c.SearchCharacters(ctx, CharacterSearchRequest{Query: "hero", Page: 1, PerPage: 10})
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":10},"characters":[{"id":4,"name":{"full":"Character Search","native":"Character Search","userPreferred":"Character Search"},"image":{"large":"l","medium":"m"},"favourites":4,"siteUrl":"u"}]}}}`))
			},
			operation: "character.search",
			params:    `{"query":"hero","page":1,"per_page":10}`,
			ttl:       TTLCharacterSearch,
			verify: func(t *testing.T, got any) {
				page := got.(*Page)
				if len(page.Characters) != 1 || page.Characters[0].ID != 4 {
					t.Fatalf("page = %+v", page)
				}
			},
		},
		{
			name: "character detail",
			call: func(ctx context.Context, c *CachedClient) (any, error) {
				return c.GetCharacter(ctx, CharacterRequest{ID: 5})
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"data":{"Character":{"id":5,"name":{"full":"Character Detail","native":"Character Detail","userPreferred":"Character Detail"},"image":{"large":"l","medium":"m"},"favourites":5,"siteUrl":"u","media":{"nodes":[{"id":51,"title":{"romaji":"Related"},"description":"desc","coverImage":{"large":"l","extraLarge":"xl","medium":"m"},"bannerImage":"b","genres":["Drama"],"status":"FINISHED","isAdult":false,"popularity":51}]}}}}`))
			},
			operation: "character.detail",
			params:    `{"id":5}`,
			ttl:       TTLCharacterDetail,
			verify: func(t *testing.T, got any) {
				character := got.(*Character)
				if character.ID != 5 || character.Name.Full != "Character Detail" {
					t.Fatalf("character = %+v", character)
				}
			},
		},
		{
			name: "staff search",
			call: func(ctx context.Context, c *CachedClient) (any, error) {
				return c.SearchStaff(ctx, StaffSearchRequest{Query: "staff", Page: 1, PerPage: 10})
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":10},"staff":[{"id":6,"name":{"full":"Staff Search","native":"Staff Search","userPreferred":"Staff Search"},"image":{"large":"l","medium":"m"},"favourites":6,"siteUrl":"u"}]}}}`))
			},
			operation: "staff.search",
			params:    `{"query":"staff","page":1,"per_page":10}`,
			ttl:       TTLStaffSearch,
			verify: func(t *testing.T, got any) {
				page := got.(*Page)
				if len(page.Staff) != 1 || page.Staff[0].ID != 6 {
					t.Fatalf("page = %+v", page)
				}
			},
		},
		{
			name: "staff detail",
			call: func(ctx context.Context, c *CachedClient) (any, error) { return c.GetStaff(ctx, StaffRequest{ID: 7}) },
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"data":{"Staff":{"id":7,"name":{"full":"Staff Detail","native":"Staff Detail","userPreferred":"Staff Detail"},"image":{"large":"l","medium":"m"},"favourites":7,"siteUrl":"u","staffMedia":{"nodes":[{"id":71,"title":{"romaji":"Staff Media"},"description":"desc","coverImage":{"large":"l","extraLarge":"xl","medium":"m"},"bannerImage":"b","genres":["Comedy"],"status":"RELEASING","isAdult":true,"popularity":71}]}}}}`))
			},
			operation: "staff.detail",
			params:    `{"id":7}`,
			ttl:       TTLStaffDetail,
			verify: func(t *testing.T, got any) {
				staff := got.(*Staff)
				if staff.ID != 7 || staff.Name.Full != "Staff Detail" {
					t.Fatalf("staff = %+v", staff)
				}
			},
		},
		{
			name: "studio search",
			call: func(ctx context.Context, c *CachedClient) (any, error) {
				return c.SearchStudios(ctx, StudioSearchRequest{Query: "studio", Page: 1, PerPage: 10})
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":10},"studios":[{"id":8,"name":"Studio Search","isAnimationStudio":true,"favourites":8,"siteUrl":"u"}]}}}`))
			},
			operation: "studio.search",
			params:    `{"query":"studio","page":1,"per_page":10}`,
			ttl:       TTLStudioSearch,
			verify: func(t *testing.T, got any) {
				page := got.(*Page)
				if len(page.Studios) != 1 || page.Studios[0].ID != 8 {
					t.Fatalf("page = %+v", page)
				}
			},
		},
		{
			name: "studio detail",
			call: func(ctx context.Context, c *CachedClient) (any, error) { return c.GetStudio(ctx, StudioRequest{ID: 9}) },
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"data":{"Studio":{"id":9,"name":"Studio Detail","isAnimationStudio":false,"favourites":9,"siteUrl":"u","media":{"nodes":[{"id":91,"title":{"romaji":"Studio Media"},"description":"desc","coverImage":{"large":"l","extraLarge":"xl","medium":"m"},"bannerImage":"b","genres":["Drama"],"status":"FINISHED","isAdult":false,"popularity":91}]}}}}`))
			},
			operation: "studio.detail",
			params:    `{"id":9}`,
			ttl:       TTLStudioDetail,
			verify: func(t *testing.T, got any) {
				studio := got.(*Studio)
				if studio.ID != 9 || studio.Name != "Studio Detail" {
					t.Fatalf("studio = %+v", studio)
				}
			},
		},
		{
			name: "public user list",
			call: func(ctx context.Context, c *CachedClient) (any, error) {
				uid := 123
				return c.GetPublicUserList(ctx, PublicUserListRequest{UserID: &uid, Type: MediaTypeAnime, Status: StatusReleasing, Limit: 12})
			},
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{"data":{"Page":{"pageInfo":{"total":1,"currentPage":1,"lastPage":1,"hasNextPage":false,"perPage":12},"mediaList":[{"id":10,"status":"CURRENT","score":8.5,"progress":5,"updatedAt":1234,"media":{"id":101,"title":{"romaji":"List Media"},"description":"desc","coverImage":{"large":"l","extraLarge":"xl","medium":"m"},"bannerImage":"b","genres":["Action"],"status":"RELEASING","isAdult":true,"popularity":101}}]}}}`))
			},
			operation: "user.media_list",
			params:    `{"user_id":123,"type":"ANIME","status":"RELEASING","limit":12}`,
			ttl:       TTLUserMediaList,
			verify: func(t *testing.T, got any) {
				page := got.(*Page)
				if len(page.MediaList) != 1 || page.MediaList[0].ID != 10 || page.MediaList[0].Media == nil || !page.MediaList[0].Media.IsAdult {
					t.Fatalf("page = %+v", page)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := newTestClient(t, tc.handler)
			fakeCache := &fakeProviderCache{}
			cached := NewCachedClient(client, fakeCache, logging.New("development"))
			got, err := tc.call(context.Background(), cached)
			if err != nil {
				t.Fatalf("call returned error: %v", err)
			}
			tc.verify(t, got)
			assertAniListCachedRequest(t, fakeCache, tc.operation, tc.params, tc.ttl)
		})
	}
}
