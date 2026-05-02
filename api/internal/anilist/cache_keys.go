package anilist

import (
	"fmt"
	"time"

	"github.com/vasujain275/milo/internal/providercache"
)

// Cache TTLs.
//
// Freshness windows stay fairly short because stale provider responses can be
// served for several days when the cache has a valid stale copy.
const (
	TTLAnimeMetadata = 24 * time.Hour
	TTLSearchResults = 2 * time.Hour
	TTLPopularAnime  = 26 * time.Hour
	TTLSeasonalAnime = 26 * time.Hour
	TTLTrendingAnime = 26 * time.Hour

	TTLMediaDetail     = 24 * time.Hour
	TTLMediaSearch     = 2 * time.Hour
	TTLMediaBrowse     = 26 * time.Hour
	TTLCharacterSearch = 2 * time.Hour
	TTLCharacterDetail = 7 * 24 * time.Hour
	TTLStaffSearch     = 2 * time.Hour
	TTLStaffDetail     = 7 * 24 * time.Hour
	TTLStudioSearch    = 2 * time.Hour
	TTLStudioDetail    = 7 * 24 * time.Hour
	TTLUserMediaList   = 1 * time.Hour
)

// AniList cache entries may remain useful for up to a week after expiry.
var anilistCacheStaleTTL = 7 * 24 * time.Hour

// Cache key patterns.
func KeyAnimeByID(id int) string {
	return fmt.Sprintf("anilist:anime:%d", id)
}

func KeySearchAnime(query string, page, perPage int) string {
	return fmt.Sprintf("anilist:search:%s:page:%d:perpage:%d", query, page, perPage)
}

func KeyPopularAnime(page, perPage int) string {
	page, perPage = normalizePageParams(page, perPage)
	return providerCacheKey("anime.popular", animeListRequestParams{
		Page:        page,
		PerPage:     perPage,
		AdultPolicy: "allow",
	})
}

func KeySeasonalAnime(year int, season string, page, perPage int) string {
	page, perPage = normalizePageParams(page, perPage)
	return providerCacheKey("anime.seasonal", animeSeasonalRequestParams{
		Year:        year,
		Season:      season,
		Page:        page,
		PerPage:     perPage,
		AdultPolicy: "allow",
	})
}

func KeyTrendingAnime(page, perPage int) string {
	page, perPage = normalizePageParams(page, perPage)
	return providerCacheKey("anime.trending", animeListRequestParams{
		Page:        page,
		PerPage:     perPage,
		AdultPolicy: "allow",
	})
}

func KeyMediaSearch(req MediaSearchRequest) string {
	return providerCacheKey("media.search", req)
}

func KeyMediaDetail(req MediaRequest) string {
	return providerCacheKey("media.detail", req)
}

func KeyMediaBrowse(req BrowseRequest) string {
	return providerCacheKey("media.browse", req)
}

func KeyCharacterSearch(req CharacterSearchRequest) string {
	return providerCacheKey("character.search", req)
}

func KeyCharacterDetail(req CharacterRequest) string {
	return providerCacheKey("character.detail", req)
}

func KeyStaffSearch(req StaffSearchRequest) string {
	return providerCacheKey("staff.search", req)
}

func KeyStaffDetail(req StaffRequest) string {
	return providerCacheKey("staff.detail", req)
}

func KeyStudioSearch(req StudioSearchRequest) string {
	return providerCacheKey("studio.search", req)
}

func KeyStudioDetail(req StudioRequest) string {
	return providerCacheKey("studio.detail", req)
}

func KeyPublicUserList(req PublicUserListRequest) string {
	return providerCacheKey("user.media_list", req)
}

func providerCacheKey(operation string, params any) string {
	hash, err := providercache.RequestHash(providercache.Request{
		Provider:  providercache.ProviderAniList,
		Operation: operation,
		Params:    params,
	})
	if err != nil {
		panic(err)
	}
	return providercache.RedisKey(providercache.ProviderAniList, operation, hash)
}
