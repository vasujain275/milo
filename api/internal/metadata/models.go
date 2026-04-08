package metadata

import (
	"time"
)

// TitleMetadata is the unified metadata structure for all content types
type TitleMetadata struct {
	// Core identity
	ID         string `json:"id"`          // Internal unified ID (UUID)
	ProviderID string `json:"provider_id"` // TMDB ID or AniList ID
	Provider   string `json:"provider"`    // "tmdb" or "anilist"

	// Basic info
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title,omitempty"`
	Synopsis      string `json:"synopsis"`
	TitleType     string `json:"title_type"` // "movie", "tv", "anime"

	// Media
	PosterURL   string `json:"poster_url"`
	BackdropURL string `json:"backdrop_url,omitempty"`

	// Classification
	Genres []string `json:"genres"`
	Themes []string `json:"themes,omitempty"` // AniList has themes

	// Details
	Year         int    `json:"year"`
	Status       string `json:"status"` // "released", "airing", "upcoming", "completed"
	EpisodeCount *int   `json:"episode_count,omitempty"`
	Runtime      *int   `json:"runtime,omitempty"`

	// Ratings
	Rating     float64 `json:"rating"`
	Popularity int     `json:"popularity"`

	// Airing info (for ongoing content)
	NextAiring *time.Time `json:"next_airing,omitempty"`

	// Metadata
	FetchedAt time.Time `json:"fetched_at"`
}

// MetadataKey uniquely identifies cached metadata
type MetadataKey struct {
	Provider   string
	ProviderID string
	TitleType  string
}

// DiscoverFilters for filtering discover results
type DiscoverFilters struct {
	Genres []string
	Year   int
	SortBy string
	Page   int
}
