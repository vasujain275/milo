package tmdb

import "context"

// TMDBClient defines the interface for TMDB operations
// Both Client and CachedClient implement this interface
type TMDBClient interface {
	GetPopularMoviesByGenre(ctx context.Context, genreID int) ([]Movie, error)
	GetPopularTVShowsByGenre(ctx context.Context, genreID int) ([]TVShow, error)
	GetPopularAnime(ctx context.Context) ([]TVShow, error)
	GetMovieByID(ctx context.Context, id int) (*MovieDetails, error)
	GetTVShowByID(ctx context.Context, id int) (*TVShowDetails, error)

	Search(ctx context.Context, req SearchRequest) (*SearchResponse, error)
	GetTitle(ctx context.Context, req TitleRequest) (*TitleDetails, error)
	GetPerson(ctx context.Context, req PersonRequest) (*PersonDetails, error)
	FindExternalID(ctx context.Context, req ExternalIDRequest) (*FindResults, error)
	GetWatchProviders(ctx context.Context, req WatchProviderRequest) (*WatchProviderResults, error)
	GetRelatedTitles(ctx context.Context, req RelatedRequest) (*TitlePage, error)
	DiscoverTitles(ctx context.Context, req DiscoverRequest) (*TitlePage, error)
	GetReferenceData(ctx context.Context, req ReferenceRequest) (*ReferenceData, error)
}

// Compile-time interface implementation checks
var (
	_ TMDBClient = (*Client)(nil)
	_ TMDBClient = (*CachedClient)(nil)
)
