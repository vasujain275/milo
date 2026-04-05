package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/vasujain275/milo/internal/logging"
)

const (
	baseURL    = "https://api.themoviedb.org/3"
	posterBase = "https://image.tmdb.org/t/p/w342"
	maxRetries = 3
	retryDelay = 1 * time.Second
)

// Client wraps TMDB API calls
type Client struct {
	apiKey     string
	httpClient *http.Client
	logger     *logging.Logger
}

// Movie represents a movie from TMDB
type Movie struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	PosterPath  string `json:"poster_path"`
	ReleaseDate string `json:"release_date"`
}

// TVShow represents a TV show from TMDB
type TVShow struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	PosterPath   string `json:"poster_path"`
	FirstAirDate string `json:"first_air_date"`
}

// Genre represents a TMDB genre
type Genre struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// MovieDetails represents detailed movie info from TMDB /movie/{id} endpoint
type MovieDetails struct {
	ID           int     `json:"id"`
	Title        string  `json:"title"`
	Overview     string  `json:"overview"`
	PosterPath   string  `json:"poster_path"`
	BackdropPath string  `json:"backdrop_path"`
	ReleaseDate  string  `json:"release_date"`
	Genres       []Genre `json:"genres"`
	Runtime      int     `json:"runtime"`      // minutes
	Status       string  `json:"status"`       // "Released", "Post Production", etc
	VoteAverage  float64 `json:"vote_average"` // 0-10 rating
	Popularity   float64 `json:"popularity"`
}

// TVShowDetails represents detailed TV show info from TMDB /tv/{id} endpoint
type TVShowDetails struct {
	ID               int     `json:"id"`
	Name             string  `json:"name"`
	Overview         string  `json:"overview"`
	PosterPath       string  `json:"poster_path"`
	BackdropPath     string  `json:"backdrop_path"`
	FirstAirDate     string  `json:"first_air_date"`
	Genres           []Genre `json:"genres"`
	EpisodeRunTime   []int   `json:"episode_run_time"` // array of runtimes
	Status           string  `json:"status"`           // "Returning Series", "Ended", etc
	NumberOfSeasons  int     `json:"number_of_seasons"`
	NumberOfEpisodes int     `json:"number_of_episodes"`
	VoteAverage      float64 `json:"vote_average"`
	Popularity       float64 `json:"popularity"`
}

// discoverResponse is the response from TMDB's discover endpoint
type discoverResponse struct {
	Results []Movie `json:"results"`
	Page    int     `json:"page"`
	Total   int     `json:"total_results"`
}

// tvDiscoverResponse is the response from TMDB's TV discover endpoint
type tvDiscoverResponse struct {
	Results []TVShow `json:"results"`
	Page    int      `json:"page"`
	Total   int      `json:"total_results"`
}

// NewClient creates a new TMDB client
func NewClient(apiKey string, logger *logging.Logger) *Client {
	return &Client{
		apiKey: apiKey,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger: logger,
	}
}

// GetPopularMoviesByGenre fetches popular movies for a given genre
func (c *Client) GetPopularMoviesByGenre(ctx context.Context, genreID int) ([]Movie, error) {
	if c.apiKey == "" {
		return nil, fmt.Errorf("TMDB API key is not configured")
	}

	url := fmt.Sprintf("%s/discover/movie?api_key=%s&with_genres=%d&sort_by=popularity.desc&page=1",
		baseURL, c.apiKey, genreID)

	var resp discoverResponse
	if err := c.makeRequest(ctx, url, &resp); err != nil {
		return nil, fmt.Errorf("failed to fetch movies for genre %d: %w", genreID, err)
	}

	c.logger.Info("fetched movies from TMDB", "genre_id", genreID, "count", len(resp.Results))
	return resp.Results, nil
}

// GetPopularTVShowsByGenre fetches popular TV shows for a given genre
func (c *Client) GetPopularTVShowsByGenre(ctx context.Context, genreID int) ([]TVShow, error) {
	if c.apiKey == "" {
		return nil, fmt.Errorf("TMDB API key is not configured")
	}

	url := fmt.Sprintf("%s/discover/tv?api_key=%s&with_genres=%d&sort_by=popularity.desc&page=1",
		baseURL, c.apiKey, genreID)

	var resp tvDiscoverResponse
	if err := c.makeRequest(ctx, url, &resp); err != nil {
		return nil, fmt.Errorf("failed to fetch TV shows for genre %d: %w", genreID, err)
	}

	c.logger.Info("fetched TV shows from TMDB", "genre_id", genreID, "count", len(resp.Results))
	return resp.Results, nil
}

// GetPopularAnime fetches popular anime from TMDB
func (c *Client) GetPopularAnime(ctx context.Context) ([]TVShow, error) {
	if c.apiKey == "" {
		return nil, fmt.Errorf("TMDB API key is not configured")
	}

	// Genre 16 = Animation, keyword 210024 = Anime
	url := fmt.Sprintf("%s/discover/tv?api_key=%s&with_genres=16&with_keywords=210024&sort_by=popularity.desc&page=1",
		baseURL, c.apiKey)

	var resp tvDiscoverResponse
	if err := c.makeRequest(ctx, url, &resp); err != nil {
		return nil, fmt.Errorf("failed to fetch anime: %w", err)
	}

	c.logger.Info("fetched anime from TMDB", "count", len(resp.Results))
	return resp.Results, nil
}

// GetMovieByID fetches detailed movie info by TMDB ID
func (c *Client) GetMovieByID(ctx context.Context, id int) (*MovieDetails, error) {
	if c.apiKey == "" {
		return nil, fmt.Errorf("TMDB API key is not configured")
	}

	url := fmt.Sprintf("%s/movie/%d?api_key=%s", baseURL, id, c.apiKey)

	var movie MovieDetails
	if err := c.makeRequest(ctx, url, &movie); err != nil {
		return nil, fmt.Errorf("failed to fetch movie %d: %w", id, err)
	}

	c.logger.Info("fetched movie from TMDB", "id", id, "title", movie.Title)
	return &movie, nil
}

// GetTVShowByID fetches detailed TV show info by TMDB ID
func (c *Client) GetTVShowByID(ctx context.Context, id int) (*TVShowDetails, error) {
	if c.apiKey == "" {
		return nil, fmt.Errorf("TMDB API key is not configured")
	}

	url := fmt.Sprintf("%s/tv/%d?api_key=%s", baseURL, id, c.apiKey)

	var show TVShowDetails
	if err := c.makeRequest(ctx, url, &show); err != nil {
		return nil, fmt.Errorf("failed to fetch TV show %d: %w", id, err)
	}

	c.logger.Info("fetched TV show from TMDB", "id", id, "title", show.Name)
	return &show, nil
}

// makeRequest makes an HTTP request with retries
func (c *Client) makeRequest(ctx context.Context, url string, target interface{}) error {
	var lastErr error

	for attempt := 0; attempt < maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(retryDelay * time.Duration(attempt)):
			}
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return fmt.Errorf("failed to create request: %w", err)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			c.logger.Warn("TMDB request failed, retrying", "attempt", attempt+1, "error", err)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			lastErr = fmt.Errorf("unexpected status code: %d", resp.StatusCode)
			if resp.StatusCode >= 500 {
				c.logger.Warn("TMDB server error, retrying", "attempt", attempt+1, "status", resp.StatusCode)
				continue
			}
			return lastErr
		}

		err = json.NewDecoder(resp.Body).Decode(target)
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("failed to decode response: %w", err)
		}

		return nil
	}

	return fmt.Errorf("request failed after %d attempts: %w", maxRetries, lastErr)
}

// GetPosterURL returns the full poster URL for a poster path
func GetPosterURL(posterPath string) string {
	if posterPath == "" {
		return ""
	}
	return posterBase + posterPath
}
