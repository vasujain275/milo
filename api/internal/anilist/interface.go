package anilist

import "context"

// AniListClient defines the interface for AniList API operations
type AniListClient interface {
	// GetAnimeByID fetches anime metadata by AniList ID
	GetAnimeByID(ctx context.Context, id int) (*Media, error)

	// SearchAnime searches for anime by query string
	SearchAnime(ctx context.Context, query string, page, perPage int) (*Page, error)

	// GetPopularAnime fetches popular anime
	GetPopularAnime(ctx context.Context, page, perPage int) (*Page, error)

	// GetSeasonalAnime fetches anime for a specific season
	GetSeasonalAnime(ctx context.Context, year int, season string, page, perPage int) (*Page, error)

	// GetTrendingAnime fetches currently trending anime
	GetTrendingAnime(ctx context.Context, page, perPage int) (*Page, error)
}
