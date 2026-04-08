package entities

import (
	"context"
	"fmt"
	"strconv"

	"github.com/vasujain275/milo/internal/anilist"
	"github.com/vasujain275/milo/internal/tmdb"
)

// Resolver defines the interface for resolving titles from external APIs
type Resolver interface {
	// ResolveByProvider resolves a title using its provider and provider ID
	ResolveByProvider(ctx context.Context, provider, providerID, titleType string) (*ExternalTitle, error)

	// ResolveFromAniList resolves a title from AniList by query
	ResolveFromAniList(ctx context.Context, query string) (*ExternalTitle, error)

	// ResolveFromTMDB resolves a title from TMDB by query
	ResolveFromTMDB(ctx context.Context, query string, titleType string) (*ExternalTitle, error)
}

type resolver struct {
	anilist anilist.AniListClient
	tmdb    tmdb.TMDBClient
}

// NewResolver creates a new resolver instance
func NewResolver(anilistClient anilist.AniListClient, tmdbClient tmdb.TMDBClient) Resolver {
	return &resolver{
		anilist: anilistClient,
		tmdb:    tmdbClient,
	}
}

// ResolveByProvider resolves a title using its provider and provider ID
// This is the main entry point for resolving titles from external APIs
func (r *resolver) ResolveByProvider(ctx context.Context, provider, providerID, titleType string) (*ExternalTitle, error) {
	switch provider {
	case "anilist":
		return r.resolveFromAniListByID(ctx, providerID)
	case "tmdb":
		return r.resolveFromTMDBByID(ctx, providerID, titleType)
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
	if r.anilist == nil {
		return nil, ErrExternalAPINotImplemented
	}

	id, err := strconv.Atoi(providerID)
	if err != nil {
		return nil, fmt.Errorf("invalid AniList ID: %w", err)
	}

	media, err := r.anilist.GetAnimeByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("fetch AniList title: %w", err)
	}

	canonicalName := media.Title.English
	if canonicalName == "" {
		canonicalName = media.Title.Romaji
	}
	if canonicalName == "" {
		canonicalName = media.Title.Native
	}

	var year *int32
	if media.SeasonYear != nil {
		val := int32(*media.SeasonYear)
		year = &val
	} else if media.StartDate.Year != nil {
		val := int32(*media.StartDate.Year)
		year = &val
	}

	posterURL := stringPointer(media.CoverImage.ExtraLarge)
	if posterURL == nil {
		posterURL = stringPointer(media.CoverImage.Large)
	}

	return &ExternalTitle{
		ProviderID:    providerID,
		ProviderURL:   stringPointer(fmt.Sprintf("https://anilist.co/anime/%d", id)),
		CanonicalName: canonicalName,
		TitleType:     TitleTypeAnime,
		Year:          year,
		PosterURL:     posterURL,
		Synopsis:      stringPointer(media.Description),
		Genres:        media.Genres,
		Themes:        []string{},
	}, nil
}

func (r *resolver) resolveFromTMDBByID(ctx context.Context, providerID, titleType string) (*ExternalTitle, error) {
	if r.tmdb == nil {
		return nil, ErrExternalAPINotImplemented
	}

	id, err := strconv.Atoi(providerID)
	if err != nil {
		return nil, fmt.Errorf("invalid TMDB ID: %w", err)
	}

	switch titleType {
	case TitleTypeMovie:
		movie, err := r.tmdb.GetMovieByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("fetch TMDB movie: %w", err)
		}
		return mapTMDBMovieDetails(providerID, movie), nil
	case TitleTypeSeries:
		show, err := r.tmdb.GetTVShowByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("fetch TMDB TV show: %w", err)
		}
		return mapTMDBTVShowDetails(providerID, show), nil
	default:
		return nil, ErrTitleTypeRequired
	}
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

func mapTMDBMovieDetails(providerID string, movie *tmdb.MovieDetails) *ExternalTitle {
	genres := make([]string, 0, len(movie.Genres))
	for _, genre := range movie.Genres {
		genres = append(genres, genre.Name)
	}

	return &ExternalTitle{
		ProviderID:    providerID,
		ProviderURL:   stringPointer(fmt.Sprintf("https://www.themoviedb.org/movie/%d", movie.ID)),
		CanonicalName: movie.Title,
		TitleType:     TitleTypeMovie,
		Year:          yearFromDate(movie.ReleaseDate),
		PosterURL:     stringPointer(tmdb.GetPosterURL(movie.PosterPath)),
		Synopsis:      stringPointer(movie.Overview),
		Genres:        genres,
		Themes:        []string{},
	}
}

func mapTMDBTVShowDetails(providerID string, show *tmdb.TVShowDetails) *ExternalTitle {
	genres := make([]string, 0, len(show.Genres))
	for _, genre := range show.Genres {
		genres = append(genres, genre.Name)
	}

	return &ExternalTitle{
		ProviderID:    providerID,
		ProviderURL:   stringPointer(fmt.Sprintf("https://www.themoviedb.org/tv/%d", show.ID)),
		CanonicalName: show.Name,
		TitleType:     TitleTypeSeries,
		Year:          yearFromDate(show.FirstAirDate),
		PosterURL:     stringPointer(tmdb.GetPosterURL(show.PosterPath)),
		Synopsis:      stringPointer(show.Overview),
		Genres:        genres,
		Themes:        []string{},
	}
}

func stringPointer(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func yearFromDate(date string) *int32 {
	if len(date) < 4 {
		return nil
	}

	year, err := strconv.Atoi(date[:4])
	if err != nil {
		return nil
	}

	value := int32(year)
	return &value
}
