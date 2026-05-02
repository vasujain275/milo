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
	providerstate "github.com/vasujain275/milo/internal/providers"
)

const (
	defaultEndpoint = "https://graphql.anilist.co"
	defaultTimeout  = 30 * time.Second
	maxRetries      = 3
	retryBaseDelay  = 500 * time.Millisecond
)

// Client implements AniListClient for the AniList GraphQL API.
type Client struct {
	endpoint   string
	httpClient *http.Client
	logger     *logging.Logger
}

// Ensure Client implements AniListClient.
var _ AniListClient = (*Client)(nil)

// NewClient creates a new AniList API client.
func NewClient(logger *logging.Logger) *Client {
	return &Client{
		endpoint: defaultEndpoint,
		httpClient: &http.Client{
			Timeout: defaultTimeout,
		},
		logger: logger,
	}
}

// graphqlRequest represents a GraphQL request body.
type graphqlRequest struct {
	Query     string                 `json:"query"`
	Variables map[string]interface{} `json:"variables,omitempty"`
}

func decodeGraphQLValue[T any](value any) (*T, error) {
	if value == nil {
		return nil, nil
	}

	payload, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal GraphQL value: %w", err)
	}

	var out T
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, fmt.Errorf("failed to unmarshal GraphQL value: %w", err)
	}
	return &out, nil
}

// doQuery executes a GraphQL query.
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
		if err := c.waitForCooldown(ctx); err != nil {
			return nil, err
		}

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
				delay := rateLimitDelay(resp, attempt)
				providerstate.SetCooldown(providerstate.ProviderAniList, delay)
				if c.logger != nil {
					c.logger.Warn("AniList upstream 429", "provider", providerstate.ProviderAniList, "attempt", attempt+1, "cooldown_delay", delay.String(), "retry_after", resp.Header.Get("Retry-After"), "rate_limit", rateInfo)
				}
				if attempt == maxRetries {
					break
				}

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
				if c.logger != nil {
					c.logger.Warn("AniList API transient failure", "status", resp.StatusCode, "attempt", attempt+1, "retry_delay", delay.String(), "rate_limit", rateInfo)
				}
				if err := waitForRetry(ctx, delay); err != nil {
					return nil, err
				}
				continue
			} else if resp.StatusCode != http.StatusOK {
				if c.logger != nil {
					c.logger.Error("AniList API error", "status", resp.StatusCode, "rate_limit", rateInfo)
				}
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

func (c *Client) waitForCooldown(ctx context.Context) error {
	started := time.Now()
	if err := providerstate.WaitForCooldown(ctx, providerstate.ProviderAniList); err != nil {
		return err
	}

	if waited := time.Since(started); waited >= 10*time.Millisecond && c.logger != nil {
		c.logger.Info("AniList cooldown wait", "provider", providerstate.ProviderAniList, "wait_ms", waited.Milliseconds())
	}
	return nil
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

func normalizePageParams(page, perPage int) (int, int) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 50 {
		perPage = 20
	}
	return page, perPage
}

func normalizeMediaType(mediaType string) string {
	if mediaType == "" {
		return MediaTypeAnime
	}
	return mediaType
}

func normalizeBrowseKind(kind string) string {
	if kind == "" {
		return BrowsePopular
	}
	return kind
}

func addEnumVar(vars map[string]interface{}, key, value string) {
	if value != "" {
		vars[key] = value
	}
}

// GetAnimeByID fetches anime metadata by AniList ID.
func (c *Client) GetAnimeByID(ctx context.Context, id int) (*Media, error) {
	return c.GetMedia(ctx, MediaRequest{Type: MediaTypeAnime, ID: &id})
}

// SearchAnime searches for anime by query string.
func (c *Client) SearchAnime(ctx context.Context, query string, page, perPage int) (*Page, error) {
	return c.SearchMedia(ctx, MediaSearchRequest{Type: MediaTypeAnime, Query: query, Page: page, PerPage: perPage, Sort: []string{"POPULARITY_DESC"}})
}

// GetPopularAnime fetches popular anime.
func (c *Client) GetPopularAnime(ctx context.Context, page, perPage int) (*Page, error) {
	return c.BrowseMedia(ctx, BrowseRequest{Type: MediaTypeAnime, Kind: BrowsePopular, Page: page, PerPage: perPage, Sort: []string{"POPULARITY_DESC"}})
}

// GetSeasonalAnime fetches anime for a specific season.
func (c *Client) GetSeasonalAnime(ctx context.Context, year int, season string, page, perPage int) (*Page, error) {
	return c.BrowseMedia(ctx, BrowseRequest{Type: MediaTypeAnime, Kind: BrowseSeasonal, SeasonYear: &year, Season: season, Page: page, PerPage: perPage, Sort: []string{"POPULARITY_DESC"}})
}

// GetTrendingAnime fetches currently trending anime.
func (c *Client) GetTrendingAnime(ctx context.Context, page, perPage int) (*Page, error) {
	return c.BrowseMedia(ctx, BrowseRequest{Type: MediaTypeAnime, Kind: BrowseTrending, Page: page, PerPage: perPage, Sort: []string{"TRENDING_DESC"}})
}

// SearchMedia searches for AniList media.
func (c *Client) SearchMedia(ctx context.Context, req MediaSearchRequest) (*Page, error) {
	req.Page, req.PerPage = normalizePageParams(req.Page, req.PerPage)
	req.Type = normalizeMediaType(req.Type)
	if len(req.Sort) == 0 {
		req.Sort = []string{"POPULARITY_DESC"}
	}

	variables := map[string]interface{}{
		"type":           req.Type,
		"query":          req.Query,
		"page":           req.Page,
		"perPage":        req.PerPage,
		"seasonYear":     req.SeasonYear,
		"genres":         req.Genres,
		"excludedGenres": req.ExcludedGenres,
		"tags":           req.Tags,
		"sort":           req.Sort,
	}
	addEnumVar(variables, "format", req.Format)
	addEnumVar(variables, "status", req.Status)
	addEnumVar(variables, "season", req.Season)

	resp, err := c.doQuery(ctx, searchMediaQuery, variables)
	if err != nil {
		return nil, err
	}

	if resp.Data == nil || resp.Data.Page == nil {
		return &Page{}, nil
	}
	return resp.Data.Page, nil
}

// GetMedia fetches a single media entry by AniList or MAL ID.
func (c *Client) GetMedia(ctx context.Context, req MediaRequest) (*Media, error) {
	req.Type = normalizeMediaType(req.Type)
	if req.ID == nil && req.IDMal == nil {
		return nil, fmt.Errorf("media request requires id or idMal")
	}

	resp, err := c.doQuery(ctx, mediaDetailQuery, map[string]interface{}{
		"type":  req.Type,
		"id":    req.ID,
		"idMal": req.IDMal,
	})
	if err != nil {
		return nil, err
	}

	if resp.Data == nil || resp.Data.Media == nil {
		return nil, fmt.Errorf("media not found")
	}
	return resp.Data.Media, nil
}

// BrowseMedia fetches broad browse results.
func (c *Client) BrowseMedia(ctx context.Context, req BrowseRequest) (*Page, error) {
	req.Page, req.PerPage = normalizePageParams(req.Page, req.PerPage)
	req.Type = normalizeMediaType(req.Type)
	req.Kind = normalizeBrowseKind(req.Kind)

	if len(req.Sort) == 0 {
		switch req.Kind {
		case BrowseTrending:
			req.Sort = []string{"TRENDING_DESC"}
		case BrowseTopRated:
			req.Sort = []string{"SCORE_DESC"}
		default:
			req.Sort = []string{"POPULARITY_DESC"}
		}
	}
	if req.Kind == BrowseUpcoming && req.Status == "" {
		req.Status = StatusNotYetReleased
	}

	variables := map[string]interface{}{
		"type":           req.Type,
		"page":           req.Page,
		"perPage":        req.PerPage,
		"seasonYear":     req.SeasonYear,
		"genres":         req.Genres,
		"excludedGenres": req.ExcludedGenres,
		"tags":           req.Tags,
		"sort":           req.Sort,
	}
	addEnumVar(variables, "format", req.Format)
	addEnumVar(variables, "status", req.Status)
	addEnumVar(variables, "season", req.Season)

	resp, err := c.doQuery(ctx, browseMediaQuery, variables)
	if err != nil {
		return nil, err
	}

	if resp.Data == nil || resp.Data.Page == nil {
		return &Page{}, nil
	}
	return resp.Data.Page, nil
}

// SearchCharacters searches AniList characters.
func (c *Client) SearchCharacters(ctx context.Context, req CharacterSearchRequest) (*Page, error) {
	req.Page, req.PerPage = normalizePageParams(req.Page, req.PerPage)

	resp, err := c.doQuery(ctx, searchCharactersQuery, map[string]interface{}{
		"query":   req.Query,
		"page":    req.Page,
		"perPage": req.PerPage,
	})
	if err != nil {
		return nil, err
	}
	if resp.Data == nil || resp.Data.Page == nil {
		return &Page{}, nil
	}
	return resp.Data.Page, nil
}

// GetCharacter fetches a single character by ID.
func (c *Client) GetCharacter(ctx context.Context, req CharacterRequest) (*Character, error) {
	if req.ID <= 0 {
		return nil, fmt.Errorf("character id is required")
	}

	resp, err := c.doQuery(ctx, characterDetailQuery, map[string]interface{}{
		"id": req.ID,
	})
	if err != nil {
		return nil, err
	}
	if resp.Data == nil || resp.Data.Character == nil {
		return nil, fmt.Errorf("character not found")
	}
	return resp.Data.Character, nil
}

// SearchStaff searches AniList staff.
func (c *Client) SearchStaff(ctx context.Context, req StaffSearchRequest) (*Page, error) {
	req.Page, req.PerPage = normalizePageParams(req.Page, req.PerPage)

	resp, err := c.doQuery(ctx, searchStaffQuery, map[string]interface{}{
		"query":   req.Query,
		"page":    req.Page,
		"perPage": req.PerPage,
	})
	if err != nil {
		return nil, err
	}
	if resp.Data == nil || resp.Data.Page == nil {
		return &Page{}, nil
	}
	return resp.Data.Page, nil
}

// GetStaff fetches a single staff member by ID.
func (c *Client) GetStaff(ctx context.Context, req StaffRequest) (*Staff, error) {
	if req.ID <= 0 {
		return nil, fmt.Errorf("staff id is required")
	}

	resp, err := c.doQuery(ctx, staffDetailQuery, map[string]interface{}{
		"id": req.ID,
	})
	if err != nil {
		return nil, err
	}
	if resp.Data == nil || resp.Data.Staff == nil {
		return nil, fmt.Errorf("staff not found")
	}
	return resp.Data.Staff, nil
}

// SearchStudios searches AniList studios.
func (c *Client) SearchStudios(ctx context.Context, req StudioSearchRequest) (*Page, error) {
	req.Page, req.PerPage = normalizePageParams(req.Page, req.PerPage)

	resp, err := c.doQuery(ctx, searchStudiosQuery, map[string]interface{}{
		"query":   req.Query,
		"page":    req.Page,
		"perPage": req.PerPage,
	})
	if err != nil {
		return nil, err
	}
	if resp.Data == nil || resp.Data.Page == nil {
		return &Page{}, nil
	}
	return resp.Data.Page, nil
}

// GetStudio fetches a single studio by ID.
func (c *Client) GetStudio(ctx context.Context, req StudioRequest) (*Studio, error) {
	if req.ID <= 0 {
		return nil, fmt.Errorf("studio id is required")
	}

	resp, err := c.doQuery(ctx, studioDetailQuery, map[string]interface{}{
		"id": req.ID,
	})
	if err != nil {
		return nil, err
	}
	if resp.Data == nil || resp.Data.Studio == nil {
		return nil, fmt.Errorf("studio not found")
	}
	return resp.Data.Studio, nil
}

// GetPublicUserList fetches a public user's media list snapshot.
func (c *Client) GetPublicUserList(ctx context.Context, req PublicUserListRequest) (*Page, error) {
	if req.Username == "" && req.UserID == nil {
		return nil, fmt.Errorf("public user list requires username or userId")
	}
	if req.Limit < 1 || req.Limit > 50 {
		req.Limit = 20
	}

	variables := map[string]interface{}{
		"username": req.Username,
		"userId":   req.UserID,
		"type":     normalizeMediaType(req.Type),
		"page":     1,
		"perPage":  req.Limit,
	}
	addEnumVar(variables, "status", req.Status)

	resp, err := c.doQuery(ctx, publicUserListQuery, variables)
	if err != nil {
		return nil, err
	}
	if resp.Data == nil || resp.Data.Page == nil {
		return &Page{}, nil
	}
	return resp.Data.Page, nil
}
