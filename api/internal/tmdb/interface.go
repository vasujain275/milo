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
}

// Compile-time interface implementation checks
var (
	_ TMDBClient = (*Client)(nil)
	_ TMDBClient = (*CachedClient)(nil)
)
