package tmdb

import (
	"time"

	"github.com/vasujain275/milo/internal/providercache"
)

// Cache TTLs.
//
// Freshness windows stay fairly short because stale provider responses can be
// served for several days when the cache has a valid stale copy.
const (
	TTLDiscoverResults = 26 * time.Hour
	TTLTitleMetadata   = 24 * time.Hour
	TTLReferenceData   = 30 * 24 * time.Hour

	TTLSearchResults    = 2 * time.Hour
	TTLPersonMetadata   = 7 * 24 * time.Hour
	TTLExternalIDLookup = 7 * 24 * time.Hour
	TTLWatchProviders   = 12 * time.Hour
	TTLRelatedTitles    = 24 * time.Hour
	TTLDiscoverTitles   = 24 * time.Hour
)

// TMDb cache entries may remain useful for up to a week after expiry.
var tmdbCacheStaleTTL = 7 * 24 * time.Hour

// Cache key patterns mirror provider-cache request keys used by CachedClient.
func KeyDiscoverMovie(genreID int) string {
	return providerCacheKey("discover.movie.by_genre", genreRequestParams{GenreID: genreID})
}

func KeyDiscoverTV(genreID int) string {
	return providerCacheKey("discover.tv.by_genre", genreRequestParams{GenreID: genreID})
}

func KeyDiscoverAnime() string {
	return providerCacheKey("discover.tv.anime", struct{}{})
}

func KeyTitleMovie(id int) string {
	return KeyMovieDetails(id)
}

func KeyTitleTV(id int) string {
	return KeyTVShowDetails(id)
}

func KeyMovieDetails(id int) string {
	return providerCacheKey("movie.detail", idRequestParams{ID: id})
}

func KeyTVShowDetails(id int) string {
	return providerCacheKey("tv.detail", idRequestParams{ID: id})
}

func providerCacheKey(operation string, params any) string {
	hash, err := providercache.RequestHash(providercache.Request{
		Provider:  providercache.ProviderTMDB,
		Operation: operation,
		Params:    params,
	})
	if err != nil {
		panic(err)
	}
	return providercache.RedisKey(providercache.ProviderTMDB, operation, hash)
}
