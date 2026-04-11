package anilist

import (
	"fmt"
	"time"
)

// Cache TTLs
const (
	TTLAnimeMetadata = 24 * time.Hour // Individual anime metadata
	TTLSearchResults = 2 * time.Hour  // Search and listing results
	TTLPopularAnime  = 26 * time.Hour // Discover source list, refreshed daily with buffer
	TTLSeasonalAnime = 26 * time.Hour // Discover source list, refreshed daily with buffer
	TTLTrendingAnime = 26 * time.Hour // Discover source list, refreshed daily with buffer
)

// Cache key patterns
func KeyAnimeByID(id int) string {
	return fmt.Sprintf("anilist:anime:%d", id)
}

func KeySearchAnime(query string, page, perPage int) string {
	return fmt.Sprintf("anilist:search:%s:page:%d:perpage:%d", query, page, perPage)
}

func KeyPopularAnime(page, perPage int) string {
	return fmt.Sprintf("anilist:popular:page:%d:perpage:%d", page, perPage)
}

func KeySeasonalAnime(year int, season string, page, perPage int) string {
	return fmt.Sprintf("anilist:seasonal:%d:%s:page:%d:perpage:%d", year, season, page, perPage)
}

func KeyTrendingAnime(page, perPage int) string {
	return fmt.Sprintf("anilist:trending:page:%d:perpage:%d", page, perPage)
}
