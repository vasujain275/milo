package tmdb

import (
	"fmt"
	"time"
)

// Cache TTLs
const (
	TTLDiscoverResults = 26 * time.Hour     // Discover source lists refreshed daily with buffer
	TTLTitleMetadata   = 24 * time.Hour     // Individual title metadata
	TTLReferenceData   = 7 * 24 * time.Hour // Genre lists, etc.
)

// Cache key patterns
func KeyDiscoverMovie(genreID int) string {
	return fmt.Sprintf("tmdb:discover:movie:%d", genreID)
}

func KeyDiscoverTV(genreID int) string {
	return fmt.Sprintf("tmdb:discover:tv:%d", genreID)
}

func KeyDiscoverAnime() string {
	return "tmdb:discover:anime"
}

func KeyTitleMovie(id int) string {
	return fmt.Sprintf("tmdb:title:movie:%d", id)
}

func KeyTitleTV(id int) string {
	return fmt.Sprintf("tmdb:title:tv:%d", id)
}

func KeyMovieDetails(id int) string {
	return fmt.Sprintf("tmdb:movie:%d", id)
}

func KeyTVShowDetails(id int) string {
	return fmt.Sprintf("tmdb:tv:%d", id)
}
