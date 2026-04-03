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

// AniList OAuth constants
const (
	anilistAuthURL  = "https://anilist.co/api/v2/oauth/authorize"
	anilistTokenURL = "https://anilist.co/api/v2/oauth/token"
	anilistGraphQL  = "https://graphql.anilist.co"
)

// AniList token request (form-encoded also works)
type anilistTokenRequest struct {
	GrantType    string `json:"grant_type"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	RedirectURI  string `json:"redirect_uri"`
	Code         string `json:"code"`
}

// AniList token response
type anilistTokenResponse struct {
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	AccessToken string `json:"access_token"`
}

// AniList GraphQL response for Viewer query
type anilistViewerResponse struct {
	Data struct {
		Viewer struct {
			ID     int    `json:"id"`
			Name   string `json:"name"`
			Avatar struct {
				Large string `json:"large"`
			} `json:"avatar"`
		} `json:"Viewer"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// buildAniListAuthURL creates the OAuth authorization URL
func buildAniListAuthURL(cfg ProviderConfig, state string) string {
	u, _ := url.Parse(anilistAuthURL)
	q := u.Query()
	q.Set("client_id", cfg.ClientID)
	q.Set("redirect_uri", cfg.RedirectURI)
	q.Set("response_type", "code")
	q.Set("state", state)
	u.RawQuery = q.Encode()
	return u.String()
}

// exchangeAniListCode exchanges authorization code for tokens
func exchangeAniListCode(ctx context.Context, client *http.Client, cfg ProviderConfig, code string) (*TokenData, error) {
	reqBody := anilistTokenRequest{
		GrantType:    "authorization_code",
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		RedirectURI:  cfg.RedirectURI,
		Code:         code,
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", anilistTokenURL, bytes.NewReader(jsonBody))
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

	var tokenResp anilistTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	if tokenResp.AccessToken == "" {
		return nil, fmt.Errorf("empty access token in response")
	}

	// AniList tokens last ~1 year, ExpiresIn is in seconds
	// Use a default of 365 days if not provided
	expiresIn := tokenResp.ExpiresIn
	if expiresIn == 0 {
		expiresIn = 365 * 24 * 60 * 60 // 1 year in seconds
	}

	return &TokenData{
		AccessToken:  tokenResp.AccessToken,
		RefreshToken: nil, // AniList doesn't provide refresh tokens
		ExpiresAt:    time.Now().Add(time.Duration(expiresIn) * time.Second),
	}, nil
}

// fetchAniListProfile fetches the authenticated user's profile
func fetchAniListProfile(ctx context.Context, client *http.Client, accessToken string) (*ProviderProfile, error) {
	query := `query { Viewer { id name avatar { large } } }`

	reqBody, err := json.Marshal(map[string]string{"query": query})
	if err != nil {
		return nil, fmt.Errorf("marshal query: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", anilistGraphQL, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("profile request failed: status %d", resp.StatusCode)
	}

	var viewerResp anilistViewerResponse
	if err := json.NewDecoder(resp.Body).Decode(&viewerResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	if len(viewerResp.Errors) > 0 {
		return nil, fmt.Errorf("graphql error: %s", viewerResp.Errors[0].Message)
	}

	if viewerResp.Data.Viewer.ID == 0 {
		return nil, fmt.Errorf("empty viewer in response")
	}

	return &ProviderProfile{
		ID:       fmt.Sprintf("%d", viewerResp.Data.Viewer.ID),
		Username: viewerResp.Data.Viewer.Name,
		Avatar:   viewerResp.Data.Viewer.Avatar.Large,
	}, nil
}
