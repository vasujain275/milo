package anilist

import (
	"testing"

	"github.com/vasujain275/milo/internal/providercache"
)

func TestAniListCacheKeyHelpersMatchProviderCacheRedisKeys(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		got  func() string
		req  providercache.Request
	}{
		{
			name: "popular",
			got:  func() string { return KeyPopularAnime(1, 20) },
			req: providercache.Request{
				Provider:  providercache.ProviderAniList,
				Operation: "anime.popular",
				Params: struct {
					Page        int    `json:"page"`
					PerPage     int    `json:"per_page"`
					AdultPolicy string `json:"adult_policy"`
				}{Page: 1, PerPage: 20, AdultPolicy: "allow"},
			},
		},
		{
			name: "trending",
			got:  func() string { return KeyTrendingAnime(1, 20) },
			req: providercache.Request{
				Provider:  providercache.ProviderAniList,
				Operation: "anime.trending",
				Params: struct {
					Page        int    `json:"page"`
					PerPage     int    `json:"per_page"`
					AdultPolicy string `json:"adult_policy"`
				}{Page: 1, PerPage: 20, AdultPolicy: "allow"},
			},
		},
		{
			name: "seasonal",
			got:  func() string { return KeySeasonalAnime(2025, SeasonSpring, 1, 20) },
			req: providercache.Request{
				Provider:  providercache.ProviderAniList,
				Operation: "anime.seasonal",
				Params: struct {
					Year        int    `json:"year"`
					Season      string `json:"season"`
					Page        int    `json:"page"`
					PerPage     int    `json:"per_page"`
					AdultPolicy string `json:"adult_policy"`
				}{Year: 2025, Season: SeasonSpring, Page: 1, PerPage: 20, AdultPolicy: "allow"},
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			hash, err := providercache.RequestHash(tt.req)
			if err != nil {
				t.Fatalf("RequestHash: %v", err)
			}
			want := providercache.RedisKey(tt.req.Provider, tt.req.Operation, hash)
			if got := tt.got(); got != want {
				t.Fatalf("key = %q, want %q", got, want)
			}
		})
	}
}
