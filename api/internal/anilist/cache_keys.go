package anilist

import (
	"fmt"
	"time"
)

// Cache TTLs
const (
	TTLAnimeMetadata = 24 * time.Hour // Individual anime metadata
	TTLSearchResults = 2 * time.Hour  // Search and listing results
	TTLPopularAnime  = 2 * time.Hour  // Popular anime lists
	TTLSeasonalAnime = 6 * time.Hour  // Seasonal anime lists
	TTLTrendingAnime = 1 * time.Hour  // Trending anime lists (changes frequently)
)

// Cache key patterns
func KeyAnimeByID(id int) string {
	return fmt.Sprintf("anilist:anime:%d", id)
}

func KeySearchAnime(query string, page int) string {
	return fmt.Sprintf("anilist:search:%s:page:%d", query, page)
}

func KeyPopularAnime(page int) string {
	return fmt.Sprintf("anilist:popular:page:%d", page)
}

func KeySeasonalAnime(year int, season string, page int) string {
	return fmt.Sprintf("anilist:seasonal:%d:%s:page:%d", year, season, page)
}

func KeyTrendingAnime(page int) string {
	return fmt.Sprintf("anilist:trending:page:%d", page)
}
