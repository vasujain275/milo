package anilist

import "context"

// AniListClient defines the interface for AniList API operations.
type AniListClient interface {
	// Existing anime-specific helpers.
	GetAnimeByID(ctx context.Context, id int) (*Media, error)
	SearchAnime(ctx context.Context, query string, page, perPage int) (*Page, error)
	GetPopularAnime(ctx context.Context, page, perPage int) (*Page, error)
	GetSeasonalAnime(ctx context.Context, year int, season string, page, perPage int) (*Page, error)
	GetTrendingAnime(ctx context.Context, page, perPage int) (*Page, error)

	// Broader read methods.
	SearchMedia(ctx context.Context, req MediaSearchRequest) (*Page, error)
	GetMedia(ctx context.Context, req MediaRequest) (*Media, error)
	BrowseMedia(ctx context.Context, req BrowseRequest) (*Page, error)
	SearchCharacters(ctx context.Context, req CharacterSearchRequest) (*Page, error)
	GetCharacter(ctx context.Context, req CharacterRequest) (*Character, error)
	SearchStaff(ctx context.Context, req StaffSearchRequest) (*Page, error)
	GetStaff(ctx context.Context, req StaffRequest) (*Staff, error)
	SearchStudios(ctx context.Context, req StudioSearchRequest) (*Page, error)
	GetStudio(ctx context.Context, req StudioRequest) (*Studio, error)
	GetPublicUserList(ctx context.Context, req PublicUserListRequest) (*Page, error)
}
