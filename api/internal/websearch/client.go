package websearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultTavilyBaseURL = "https://api.tavily.com"

// Result is a normalized web search result for the agent.
type Result struct {
	Title   string `json:"title" yaml:"title"`
	URL     string `json:"url" yaml:"url"`
	Snippet string `json:"snippet,omitempty" yaml:"snippet,omitempty"`
	Source  string `json:"source" yaml:"source"`
}

// SearchRequest configures a normalized web search.
type SearchRequest struct {
	Query string
	Limit int
}

// Client searches the web.
type Client interface {
	Search(ctx context.Context, req SearchRequest) ([]Result, error)
}

// TavilyClient wraps Tavily Search API.
type TavilyClient struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

func NewTavilyClient(apiKey string) *TavilyClient {
	return &TavilyClient{
		apiKey:  strings.TrimSpace(apiKey),
		baseURL: defaultTavilyBaseURL,
		httpClient: &http.Client{
			Timeout: 12 * time.Second,
		},
	}
}

func (c *TavilyClient) Search(ctx context.Context, req SearchRequest) ([]Result, error) {
	if strings.TrimSpace(c.apiKey) == "" {
		return nil, fmt.Errorf("Tavily API key is not configured")
	}
	query := strings.TrimSpace(req.Query)
	if query == "" {
		return nil, fmt.Errorf("query is required")
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 5
	}
	if limit > 10 {
		limit = 10
	}

	baseURL := strings.TrimRight(c.baseURL, "/")
	if baseURL == "" {
		baseURL = defaultTavilyBaseURL
	}
	endpoint, err := url.Parse(baseURL + "/search")
	if err != nil {
		return nil, fmt.Errorf("invalid Tavily endpoint: %w", err)
	}

	payload := tavilySearchRequest{
		Query:       query,
		MaxResults:  limit,
		SearchDepth: "basic",
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode Tavily request: %w", err)
	}

	httpClient := c.httpClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 12 * time.Second}
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("Tavily request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Tavily returned status %d", resp.StatusCode)
	}

	var payloadResp tavilySearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&payloadResp); err != nil {
		return nil, fmt.Errorf("decode Tavily response: %w", err)
	}

	results := make([]Result, 0, len(payloadResp.Results))
	for _, item := range payloadResp.Results {
		if strings.TrimSpace(item.URL) == "" || strings.TrimSpace(item.Title) == "" {
			continue
		}
		results = append(results, Result{
			Title:   strings.TrimSpace(item.Title),
			URL:     strings.TrimSpace(item.URL),
			Snippet: strings.TrimSpace(item.Content),
			Source:  "tavily",
		})
		if len(results) >= limit {
			break
		}
	}
	return results, nil
}

type tavilySearchRequest struct {
	Query       string `json:"query"`
	MaxResults  int    `json:"max_results"`
	SearchDepth string `json:"search_depth"`
}

type tavilySearchResponse struct {
	Results []struct {
		Title   string `json:"title"`
		URL     string `json:"url"`
		Content string `json:"content"`
	} `json:"results"`
}
