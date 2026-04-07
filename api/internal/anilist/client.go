package anilist

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/vasujain275/milo/internal/logging"
)

const (
	defaultEndpoint = "https://graphql.anilist.co"
	defaultTimeout  = 30 * time.Second
	maxRetries      = 3
	retryBaseDelay  = 500 * time.Millisecond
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

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, fmt.Errorf("failed to create request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "Milo/1.0 (+https://github.com/vasujain275/milo)")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			c.logger.Warn("AniList request failed", "attempt", attempt+1, "error", err)
		} else {
			respBody, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()
			if readErr != nil {
				return nil, fmt.Errorf("failed to read response: %w", readErr)
			}
			rateInfo := rateLimitInfo(resp)
			if resp.StatusCode == http.StatusTooManyRequests {
				lastErr = fmt.Errorf("AniList API rate limited%s", rateInfo)
				if attempt == maxRetries {
					break
				}

				delay := rateLimitDelay(resp, attempt)
				c.logger.Warn("AniList rate limited", "attempt", attempt+1, "delay", delay.String(), "rate_limit", rateInfo)
				if err := waitForRetry(ctx, delay); err != nil {
					return nil, err
				}
				continue
			} else if resp.StatusCode >= 500 {
				lastErr = fmt.Errorf("AniList API status %d%s", resp.StatusCode, rateInfo)
				if attempt == maxRetries {
					break
				}

				delay := retryDelay(attempt)
				c.logger.Warn("AniList API transient failure", "status", resp.StatusCode, "attempt", attempt+1, "delay", delay.String(), "rate_limit", rateInfo)
				if err := waitForRetry(ctx, delay); err != nil {
					return nil, err
				}
				continue
			} else if resp.StatusCode != http.StatusOK {
				c.logger.Error("AniList API error", "status", resp.StatusCode, "rate_limit", rateInfo, "body", string(respBody))
				return nil, fmt.Errorf("AniList API returned status %d%s", resp.StatusCode, rateInfo)
			} else {
				var gqlResp GraphQLResponse
				if err := json.Unmarshal(respBody, &gqlResp); err != nil {
					return nil, fmt.Errorf("failed to unmarshal response: %w", err)
				}
				if len(gqlResp.Errors) > 0 {
					return nil, fmt.Errorf("GraphQL error: %s", gqlResp.Errors[0].Message)
				}
				return &gqlResp, nil
			}
		}
		if attempt < maxRetries {
			if err := waitForRetry(ctx, retryDelay(attempt)); err != nil {
				return nil, err
			}
		}
	}
	return nil, fmt.Errorf("failed to execute request after retries: %w", lastErr)
}

func rateLimitInfo(resp *http.Response) string {
	limit := resp.Header.Get("X-RateLimit-Limit")
	remaining := resp.Header.Get("X-RateLimit-Remaining")
	reset := resp.Header.Get("X-RateLimit-Reset")
	retryAfter := resp.Header.Get("Retry-After")
	if limit == "" && remaining == "" && reset == "" && retryAfter == "" {
		return ""
	}
	return fmt.Sprintf(" (rate_limit limit=%s remaining=%s reset=%s retry_after=%s)", valueOrDash(limit), valueOrDash(remaining), valueOrDash(reset), valueOrDash(retryAfter))
}

func retryDelay(attempt int) time.Duration {
	return time.Duration(attempt+1) * retryBaseDelay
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

	return retryDelay(attempt)
}

func waitForRetry(ctx context.Context, delay time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
		return nil
	}
}

func valueOrDash(v string) string {
	if v == "" {
		return "-"
	}
	return v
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
