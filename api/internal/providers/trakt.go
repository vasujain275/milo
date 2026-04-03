package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Trakt OAuth constants
const (
	traktAuthURL  = "https://trakt.tv/oauth/authorize"
	traktTokenURL = "https://api.trakt.tv/oauth/token"
	traktAPIBase  = "https://api.trakt.tv"
)

// Trakt token request (JSON body)
type traktTokenRequest struct {
	Code         string `json:"code,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	RedirectURI  string `json:"redirect_uri"`
	GrantType    string `json:"grant_type"`
}

// Trakt token response
type traktTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
	CreatedAt    int64  `json:"created_at"`
}

// Trakt user settings response
type traktSettingsResponse struct {
	User struct {
		Username string `json:"username"`
		IDs      struct {
			Slug string `json:"slug"`
			UUID string `json:"uuid"`
		} `json:"ids"`
		Images struct {
			Avatar struct {
				Full string `json:"full"`
			} `json:"avatar"`
		} `json:"images"`
	} `json:"user"`
}

// buildTraktAuthURL creates the OAuth authorization URL
func buildTraktAuthURL(cfg ProviderConfig, state string) string {
	u, _ := url.Parse(traktAuthURL)
	q := u.Query()
	q.Set("client_id", cfg.ClientID)
	q.Set("redirect_uri", cfg.RedirectURI)
	q.Set("response_type", "code")
	q.Set("state", state)
	u.RawQuery = q.Encode()
	return u.String()
}

// exchangeTraktCode exchanges authorization code for tokens
func exchangeTraktCode(ctx context.Context, client *http.Client, cfg ProviderConfig, code string) (*TokenData, error) {
	reqBody := traktTokenRequest{
		Code:         code,
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		RedirectURI:  cfg.RedirectURI,
		GrantType:    "authorization_code",
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", traktTokenURL, bytes.NewReader(jsonBody))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token request failed: status %d", resp.StatusCode)
	}

	var tokenResp traktTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	if tokenResp.AccessToken == "" {
		return nil, fmt.Errorf("empty access token in response")
	}

	var refreshToken *string
	if tokenResp.RefreshToken != "" {
		refreshToken = &tokenResp.RefreshToken
	}

	// Calculate expiry from created_at + expires_in
	expiresAt := time.Unix(tokenResp.CreatedAt, 0).Add(time.Duration(tokenResp.ExpiresIn) * time.Second)

	return &TokenData{
		AccessToken:  tokenResp.AccessToken,
		RefreshToken: refreshToken,
		ExpiresAt:    expiresAt,
	}, nil
}

// refreshTraktToken refreshes tokens using refresh token
func refreshTraktToken(ctx context.Context, client *http.Client, cfg ProviderConfig, refreshToken string) (*TokenData, error) {
	reqBody := traktTokenRequest{
		RefreshToken: refreshToken,
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		RedirectURI:  cfg.RedirectURI,
		GrantType:    "refresh_token",
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", traktTokenURL, bytes.NewReader(jsonBody))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("refresh request failed: status %d", resp.StatusCode)
	}

	var tokenResp traktTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	if tokenResp.AccessToken == "" {
		return nil, fmt.Errorf("empty access token in response")
	}

	var newRefreshToken *string
	if tokenResp.RefreshToken != "" {
		newRefreshToken = &tokenResp.RefreshToken
	}

	expiresAt := time.Unix(tokenResp.CreatedAt, 0).Add(time.Duration(tokenResp.ExpiresIn) * time.Second)

	return &TokenData{
		AccessToken:  tokenResp.AccessToken,
		RefreshToken: newRefreshToken,
		ExpiresAt:    expiresAt,
	}, nil
}

// fetchTraktProfile fetches the authenticated user's profile
func fetchTraktProfile(ctx context.Context, client *http.Client, cfg ProviderConfig, accessToken string) (*ProviderProfile, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", traktAPIBase+"/users/settings", nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	// Trakt requires these headers for all API requests
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("trakt-api-key", cfg.ClientID)
	req.Header.Set("trakt-api-version", "2")
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("profile request failed: status %d", resp.StatusCode)
	}

	var settings traktSettingsResponse
	if err := json.NewDecoder(resp.Body).Decode(&settings); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	if settings.User.Username == "" {
		return nil, fmt.Errorf("empty username in response")
	}

	// Use UUID as ID, fall back to slug
	userID := settings.User.IDs.UUID
	if userID == "" {
		userID = settings.User.IDs.Slug
	}

	return &ProviderProfile{
		ID:       userID,
		Username: settings.User.Username,
		Avatar:   settings.User.Images.Avatar.Full,
	}, nil
}
