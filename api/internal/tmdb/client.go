package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/vasujain275/milo/internal/logging"
	providerstate "github.com/vasujain275/milo/internal/providers"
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

// Search executes a TMDB search request.
func (c *Client) Search(ctx context.Context, req SearchRequest) (*SearchResponse, error) {
	if err := validateMediaType(req.MediaType, MediaTypeMovie, MediaTypeTV, MediaTypeMulti, MediaTypePerson); err != nil {
		return nil, err
	}

	q := url.Values{}
	q.Set("query", req.Query)
	q.Set("page", fmt.Sprintf("%d", normalizePage(req.Page)))
	q.Set("language", normalizeLanguage(req.Language))
	if req.IncludeAdult {
		q.Set("include_adult", "true")
	} else {
		q.Set("include_adult", "false")
	}
	if req.Year != nil {
		q.Set("year", fmt.Sprintf("%d", *req.Year))
	}

	path := fmt.Sprintf("search/%s", req.MediaType)
	var resp SearchResponse
	if err := c.getJSON(ctx, path, q, &resp); err != nil {
		return nil, fmt.Errorf("failed to search TMDB: %w", err)
	}
	return &resp, nil
}

// GetTitle fetches movie or TV title details.
func (c *Client) GetTitle(ctx context.Context, req TitleRequest) (*TitleDetails, error) {
	if err := validateMediaType(req.MediaType, MediaTypeMovie, MediaTypeTV); err != nil {
		return nil, err
	}

	q := url.Values{}
	q.Set("language", normalizeLanguage(req.Language))
	if req.Region != "" {
		q.Set("region", req.Region)
	}
	if include := normalizeSlice(req.Include); len(include) > 0 {
		q.Set("append_to_response", strings.Join(include, ","))
	}

	var details TitleDetails
	if err := c.getJSON(ctx, fmt.Sprintf("%s/%d", req.MediaType, req.ID), q, &details); err != nil {
		return nil, fmt.Errorf("failed to fetch title %d: %w", req.ID, err)
	}
	return &details, nil
}

// GetPerson fetches person details.
func (c *Client) GetPerson(ctx context.Context, req PersonRequest) (*PersonDetails, error) {
	q := url.Values{}
	q.Set("language", normalizeLanguage(req.Language))
	if include := normalizeSlice(req.Include); len(include) > 0 {
		q.Set("append_to_response", strings.Join(include, ","))
	}

	var details PersonDetails
	if err := c.getJSON(ctx, fmt.Sprintf("person/%d", req.ID), q, &details); err != nil {
		return nil, fmt.Errorf("failed to fetch person %d: %w", req.ID, err)
	}
	return &details, nil
}

// FindExternalID resolves external IDs through TMDB find.
func (c *Client) FindExternalID(ctx context.Context, req ExternalIDRequest) (*FindResults, error) {
	if req.ExternalID == "" {
		return nil, fmt.Errorf("external id is required")
	}
	if req.ExternalSource == "" {
		return nil, fmt.Errorf("external source is required")
	}

	q := url.Values{}
	q.Set("external_source", req.ExternalSource)
	if req.Language != "" {
		q.Set("language", req.Language)
	}

	var results FindResults
	if err := c.getJSON(ctx, fmt.Sprintf("find/%s", req.ExternalID), q, &results); err != nil {
		return nil, fmt.Errorf("failed to resolve external id %q: %w", req.ExternalID, err)
	}
	return &results, nil
}

// GetWatchProviders fetches title watch provider availability.
func (c *Client) GetWatchProviders(ctx context.Context, req WatchProviderRequest) (*WatchProviderResults, error) {
	if err := validateMediaType(req.MediaType, MediaTypeMovie, MediaTypeTV); err != nil {
		return nil, err
	}

	q := url.Values{}
	if req.Region != "" {
		q.Set("region", req.Region)
	}

	var results WatchProviderResults
	if err := c.getJSON(ctx, fmt.Sprintf("%s/%d/watch/providers", req.MediaType, req.ID), q, &results); err != nil {
		return nil, fmt.Errorf("failed to fetch watch providers for %d: %w", req.ID, err)
	}
	return &results, nil
}

// GetRelatedTitles fetches recommendations or similar titles.
func (c *Client) GetRelatedTitles(ctx context.Context, req RelatedRequest) (*TitlePage, error) {
	if err := validateMediaType(req.MediaType, MediaTypeMovie, MediaTypeTV); err != nil {
		return nil, err
	}
	if err := validateRelation(req.Relation); err != nil {
		return nil, err
	}

	q := url.Values{}
	q.Set("language", normalizeLanguage(req.Language))
	q.Set("page", fmt.Sprintf("%d", normalizePage(req.Page)))

	var results TitlePage
	if err := c.getJSON(ctx, fmt.Sprintf("%s/%d/%s", req.MediaType, req.ID, req.Relation), q, &results); err != nil {
		return nil, fmt.Errorf("failed to fetch related titles for %d: %w", req.ID, err)
	}
	return &results, nil
}

// DiscoverTitles fetches discover results.
func (c *Client) DiscoverTitles(ctx context.Context, req DiscoverRequest) (*TitlePage, error) {
	if err := validateMediaType(req.MediaType, MediaTypeMovie, MediaTypeTV); err != nil {
		return nil, err
	}

	q := url.Values{}
	q.Set("page", fmt.Sprintf("%d", normalizePage(req.Page)))
	q.Set("language", normalizeLanguage(req.Language))
	if req.Region != "" {
		q.Set("region", req.Region)
	}
	if req.SortBy == "" {
		q.Set("sort_by", defaultDiscoverSortBy)
	} else {
		q.Set("sort_by", req.SortBy)
	}
	q.Set("include_adult", fmt.Sprintf("%t", req.IncludeAdult))
	if req.Year != nil {
		q.Set("year", fmt.Sprintf("%d", *req.Year))
	}
	queryWithIntList(q, "with_genres", req.WithGenres)
	queryWithIntList(q, "with_people", req.WithPeople)
	queryWithIntList(q, "with_keywords", req.WithKeywords)

	var results TitlePage
	if err := c.getJSON(ctx, fmt.Sprintf("discover/%s", req.MediaType), q, &results); err != nil {
		return nil, fmt.Errorf("failed to discover titles: %w", err)
	}
	return &results, nil
}

// GetReferenceData fetches genre lists and configuration data.
func (c *Client) GetReferenceData(ctx context.Context, req ReferenceRequest) (*ReferenceData, error) {
	if err := validateReferenceKind(req.Kind); err != nil {
		return nil, err
	}

	q := url.Values{}
	q.Set("language", normalizeLanguage(req.Language))

	path := req.Kind
	switch req.Kind {
	case referenceGenres:
		if err := validateMediaType(req.MediaType, MediaTypeMovie, MediaTypeTV); err != nil {
			return nil, err
		}
		path = fmt.Sprintf("genre/%s/list", req.MediaType)
	case referenceConfiguration:
		path = "configuration"
	}

	var data ReferenceData
	if err := c.getJSON(ctx, path, q, &data); err != nil {
		return nil, fmt.Errorf("failed to fetch reference data %q: %w", req.Kind, err)
	}
	return &data, nil
}

// makeRequest makes an HTTP request with retries
func (c *Client) makeRequest(ctx context.Context, url string, target interface{}) error {
	var lastErr error
	skipBackoff := false

	for attempt := 0; attempt < maxRetries; attempt++ {
		if attempt > 0 {
			if skipBackoff {
				skipBackoff = false
			} else {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(retryDelay * time.Duration(attempt)):
				}
			}
		}

		if err := c.waitForCooldown(ctx); err != nil {
			return err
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

		if resp.StatusCode == http.StatusTooManyRequests {
			resp.Body.Close()
			delay := rateLimitDelay(resp, attempt)
			providerstate.SetCooldown(tmdbCooldownKey, delay)
			lastErr = fmt.Errorf("TMDB API rate limited")
			if c.logger != nil {
				c.logger.Warn("TMDB upstream 429", "provider", tmdbCooldownKey, "attempt", attempt+1, "cooldown_delay", delay.String(), "retry_after", resp.Header.Get("Retry-After"), "status", resp.StatusCode)
			}
			if attempt == maxRetries-1 {
				break
			}
			skipBackoff = true
			if err := waitForRetry(ctx, delay); err != nil {
				return err
			}
			continue
		}

		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			lastErr = fmt.Errorf("unexpected status code: %d", resp.StatusCode)
			if resp.StatusCode >= 500 {
				if c.logger != nil {
					c.logger.Warn("TMDB server error, retrying", "attempt", attempt+1, "status", resp.StatusCode, "retry_delay", retryDelay.String())
				}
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

func (c *Client) waitForCooldown(ctx context.Context) error {
	started := time.Now()
	if err := providerstate.WaitForCooldown(ctx, tmdbCooldownKey); err != nil {
		return err
	}

	if waited := time.Since(started); waited >= 10*time.Millisecond && c.logger != nil {
		c.logger.Info("TMDB cooldown wait", "provider", tmdbCooldownKey, "wait_ms", waited.Milliseconds())
	}
	return nil
}

const tmdbCooldownKey = "tmdb"

func waitForRetry(ctx context.Context, delay time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
		return nil
	}
}

func rateLimitDelay(resp *http.Response, attempt int) time.Duration {
	if retryAfter := resp.Header.Get("Retry-After"); retryAfter != "" {
		if seconds, err := strconv.Atoi(retryAfter); err == nil && seconds > 0 {
			return time.Duration(seconds) * time.Second
		}

		if t, err := http.ParseTime(retryAfter); err == nil {
			if delay := time.Until(t); delay > 0 {
				return delay
			}
		}
	}

	if reset := resp.Header.Get("X-RateLimit-Reset"); reset != "" {
		if unixSeconds, err := strconv.ParseInt(reset, 10, 64); err == nil {
			if delay := time.Until(time.Unix(unixSeconds, 0)); delay > 0 {
				return delay
			}
		}
	}

	return retryDelay * time.Duration(attempt+1)
}

func (c *Client) getJSON(ctx context.Context, path string, query url.Values, target interface{}) error {
	reqURL, err := c.buildURL(path, query)
	if err != nil {
		return err
	}
	return c.makeRequest(ctx, reqURL, target)
}

func (c *Client) buildURL(path string, query url.Values) (string, error) {
	if c.apiKey == "" {
		return "", fmt.Errorf("TMDB API key is not configured")
	}

	u, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/" + strings.TrimLeft(path, "/")
	if query == nil {
		query = url.Values{}
	}
	query.Set("api_key", c.apiKey)
	u.RawQuery = query.Encode()
	return u.String(), nil
}

// GetPosterURL returns the full poster URL for a poster path
func GetPosterURL(posterPath string) string {
	if posterPath == "" {
		return ""
	}
	return posterBase + posterPath
}
