package entities

import (
	"context"
	"fmt"
)

// Resolver defines the interface for resolving titles from external APIs
type Resolver interface {
	// ResolveByProvider resolves a title using its provider and provider ID
	ResolveByProvider(ctx context.Context, provider, providerID string) (*ExternalTitle, error)

	// ResolveFromAniList resolves a title from AniList by query
	ResolveFromAniList(ctx context.Context, query string) (*ExternalTitle, error)

	// ResolveFromTMDB resolves a title from TMDB by query
	ResolveFromTMDB(ctx context.Context, query string, titleType string) (*ExternalTitle, error)
}

type resolver struct {
	// Future: Add HTTP client, API keys, etc.
}

// NewResolver creates a new resolver instance
func NewResolver() Resolver {
	return &resolver{}
}

// ResolveByProvider resolves a title using its provider and provider ID
// This is the main entry point for resolving titles from external APIs
func (r *resolver) ResolveByProvider(ctx context.Context, provider, providerID string) (*ExternalTitle, error) {
	switch provider {
	case "anilist":
		return r.resolveFromAniListByID(ctx, providerID)
	case "tmdb":
		return r.resolveFromTMDBByID(ctx, providerID)
	case "trakt":
		return r.resolveFromTraktByID(ctx, providerID)
	default:
		return nil, fmt.Errorf("unsupported provider: %s", provider)
	}
}

// ResolveFromAniList resolves a title from AniList by search query
func (r *resolver) ResolveFromAniList(ctx context.Context, query string) (*ExternalTitle, error) {
	// TODO: Implement AniList GraphQL API integration
	// - Query AniList search endpoint
	// - Parse response
	// - Map to ExternalTitle
	return nil, ErrExternalAPINotImplemented
}

// ResolveFromTMDB resolves a title from TMDB by search query
func (r *resolver) ResolveFromTMDB(ctx context.Context, query string, titleType string) (*ExternalTitle, error) {
	// TODO: Implement TMDB REST API integration
	// - Query TMDB search endpoint (movie or tv)
	// - Parse response
	// - Map to ExternalTitle
	return nil, ErrExternalAPINotImplemented
}

// Internal methods for resolving by ID (when we already have provider ID)

func (r *resolver) resolveFromAniListByID(ctx context.Context, providerID string) (*ExternalTitle, error) {
	// TODO: Implement AniList GraphQL API integration
	// - Query AniList by ID
	// - Parse response
	// - Map to ExternalTitle
	//
	// Example query:
	// query {
	//   Media(id: $id) {
	//     id
	//     title { romaji, english }
	//     type
	//     seasonYear
	//     coverImage { large }
	//     description
	//     genres
	//     tags { name }
	//   }
	// }
	return nil, ErrExternalAPINotImplemented
}

func (r *resolver) resolveFromTMDBByID(ctx context.Context, providerID string) (*ExternalTitle, error) {
	// TODO: Implement TMDB REST API integration
	// - GET /3/movie/{id} or /3/tv/{id}
	// - Parse response
	// - Map to ExternalTitle
	//
	// Example response fields:
	// - id, title/name, release_date/first_air_date
	// - poster_path, overview, genres, keywords
	return nil, ErrExternalAPINotImplemented
}

func (r *resolver) resolveFromTraktByID(ctx context.Context, providerID string) (*ExternalTitle, error) {
	// TODO: Implement Trakt REST API integration
	// - GET /shows/{id}?extended=full or /movies/{id}?extended=full
	// - Parse response
	// - Map to ExternalTitle
	//
	// Example response fields:
	// - ids (trakt, slug, imdb, tmdb)
	// - title, year, overview, genres
	return nil, ErrExternalAPINotImplemented
}
