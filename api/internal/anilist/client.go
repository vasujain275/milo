package anilist

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/vasujain275/milo/internal/logging"
)

const (
	defaultEndpoint = "https://graphql.anilist.co"
	defaultTimeout  = 30 * time.Second
)

// Client implements AniListClient for the AniList GraphQL API
type Client struct {
	endpoint   string
	httpClient *http.Client
	logger     *logging.Logger
}

// Ensure Client implements AniListClient
var _ AniListClient = (*Client)(nil)

// NewClient creates a new AniList API client
func NewClient(logger *logging.Logger) *Client {
	return &Client{
		endpoint: defaultEndpoint,
		httpClient: &http.Client{
			Timeout: defaultTimeout,
		},
		logger: logger,
	}
}

// graphqlRequest represents a GraphQL request body
type graphqlRequest struct {
	Query     string                 `json:"query"`
	Variables map[string]interface{} `json:"variables,omitempty"`
}

// doQuery executes a GraphQL query
func (c *Client) doQuery(ctx context.Context, query string, variables map[string]interface{}) (*GraphQLResponse, error) {
	reqBody := graphqlRequest{
		Query:     query,
		Variables: variables,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("rate limited by AniList API")
	}

	if resp.StatusCode != http.StatusOK {
		c.logger.Error("AniList API error",
			"status", resp.StatusCode,
			"body", string(respBody))
		return nil, fmt.Errorf("AniList API returned status %d", resp.StatusCode)
	}

	var gqlResp GraphQLResponse
	if err := json.Unmarshal(respBody, &gqlResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if len(gqlResp.Errors) > 0 {
		return nil, fmt.Errorf("GraphQL error: %s", gqlResp.Errors[0].Message)
	}

	return &gqlResp, nil
}

// GetAnimeByID fetches anime metadata by AniList ID
func (c *Client) GetAnimeByID(ctx context.Context, id int) (*Media, error) {
	c.logger.Debug("Fetching anime by ID", "id", id)

	resp, err := c.doQuery(ctx, mediaByIDQuery, map[string]interface{}{
		"id": id,
	})
	if err != nil {
		return nil, err
	}

	if resp.Data == nil || resp.Data.Media == nil {
		return nil, fmt.Errorf("anime not found with ID %d", id)
	}

	return resp.Data.Media, nil
}

// SearchAnime searches for anime by query string
func (c *Client) SearchAnime(ctx context.Context, query string, page, perPage int) (*Page, error) {
	c.logger.Debug("Searching anime", "query", query, "page", page)

	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 50 {
		perPage = 20
	}

	resp, err := c.doQuery(ctx, searchAnimeQuery, map[string]interface{}{
		"search":  query,
		"page":    page,
		"perPage": perPage,
	})
	if err != nil {
		return nil, err
	}

	if resp.Data == nil || resp.Data.Page == nil {
		return &Page{}, nil
	}

	return resp.Data.Page, nil
}

// GetPopularAnime fetches popular anime
func (c *Client) GetPopularAnime(ctx context.Context, page, perPage int) (*Page, error) {
	c.logger.Debug("Fetching popular anime", "page", page)

	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 50 {
		perPage = 20
	}

	resp, err := c.doQuery(ctx, popularAnimeQuery, map[string]interface{}{
		"page":    page,
		"perPage": perPage,
	})
	if err != nil {
		return nil, err
	}

	if resp.Data == nil || resp.Data.Page == nil {
		return &Page{}, nil
	}

	return resp.Data.Page, nil
}

// GetSeasonalAnime fetches anime for a specific season
func (c *Client) GetSeasonalAnime(ctx context.Context, year int, season string, page, perPage int) (*Page, error) {
	c.logger.Debug("Fetching seasonal anime", "year", year, "season", season, "page", page)

	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 50 {
		perPage = 20
	}

	resp, err := c.doQuery(ctx, seasonalAnimeQuery, map[string]interface{}{
		"season":     season,
		"seasonYear": year,
		"page":       page,
		"perPage":    perPage,
	})
	if err != nil {
		return nil, err
	}

	if resp.Data == nil || resp.Data.Page == nil {
		return &Page{}, nil
	}

	return resp.Data.Page, nil
}

// GetTrendingAnime fetches currently trending anime
func (c *Client) GetTrendingAnime(ctx context.Context, page, perPage int) (*Page, error) {
	c.logger.Debug("Fetching trending anime", "page", page)

	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 50 {
		perPage = 20
	}

	resp, err := c.doQuery(ctx, trendingAnimeQuery, map[string]interface{}{
		"page":    page,
		"perPage": perPage,
	})
	if err != nil {
		return nil, err
	}

	if resp.Data == nil || resp.Data.Page == nil {
		return &Page{}, nil
	}

	return resp.Data.Page, nil
}
