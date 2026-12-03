package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	maxProviderJSONBytes = 32 << 20

	simklIssuer       = "https://simkl.com"
	authorizeEndpoint = "https://simkl.com/oauth2/authorize"
	tokenEndpoint     = "https://api.simkl.com/oauth2/token"
	settingsEndpoint  = "https://api.simkl.com/users/settings"
	revokeEndpoint    = "https://api.simkl.com/oauth2/revoke"
	simklScopes       = "media:read media:write"
	simklAPIBase      = "https://api.simkl.com"
)

type providerEndpoints struct {
	authorize string
	token     string
	settings  string
	revoke    string
}

var officialEndpoints = providerEndpoints{authorizeEndpoint, tokenEndpoint, settingsEndpoint, revokeEndpoint}

type provider struct {
	client    *http.Client
	endpoints providerEndpoints
	clientID  string
	secret    string
	redirect  string
	apiBase   string
}

type providerToken struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
}

type providerSettings struct {
	Account struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	} `json:"account"`
}

type providerIdentity struct {
	ID          int64
	AccountType string
}

type providerHTTPError struct {
	status     int
	code       string
	retryAfter string
}

func (e providerHTTPError) Error() string { return fmt.Sprintf("SIMKL returned HTTP %d", e.status) }

func (p *provider) authorizationURL(state, challenge string) (string, error) {
	u, err := url.Parse(p.endpoints.authorize)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", p.clientID)
	q.Set("redirect_uri", p.redirect)
	q.Set("state", state)
	q.Set("scope", simklScopes)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (p *provider) exchange(ctx context.Context, code, verifier string) (providerToken, error) {
	var token providerToken
	err := p.postForm(ctx, p.endpoints.token, map[string]string{
		"code":         code,
		"redirect_uri": p.redirect, "grant_type": "authorization_code", "code_verifier": verifier,
	}, &token)
	if err != nil {
		return token, err
	}
	if token.AccessToken == "" || token.RefreshToken == "" || token.ExpiresIn <= 0 || !hasRequiredScopes(token.Scope) {
		return providerToken{}, errors.New("SIMKL token response is incomplete or lacks required scopes")
	}
	return token, nil
}

func (p *provider) refresh(ctx context.Context, refreshToken string) (providerToken, error) {
	var token providerToken
	err := p.postForm(ctx, p.endpoints.token, map[string]string{
		"refresh_token": refreshToken,
		"redirect_uri":  p.redirect, "grant_type": "refresh_token",
	}, &token)
	if err != nil {
		return token, err
	}
	if token.AccessToken == "" || token.RefreshToken == "" || token.ExpiresIn <= 0 {
		return providerToken{}, errors.New("SIMKL refresh response is incomplete")
	}
	return token, nil
}

func (p *provider) identity(ctx context.Context, accessToken string) (int64, error) {
	identity, err := p.identityDetails(ctx, accessToken)
	return identity.ID, err
}

func (p *provider) identityDetails(ctx context.Context, accessToken string) (providerIdentity, error) {
	var result providerSettings
	if err := p.getJSON(ctx, p.endpoints.settings, &result, accessToken); err != nil {
		return providerIdentity{}, err
	}
	if result.Account.ID <= 0 {
		return providerIdentity{}, errors.New("SIMKL settings response has no numeric account id")
	}
	tier := strings.ToLower(strings.TrimSpace(result.Account.Type))
	if tier != "free" && tier != "pro" && tier != "vip" {
		tier = "unknown"
	}
	return providerIdentity{ID: result.Account.ID, AccountType: tier}, nil
}

func (p *provider) getAPIJSON(ctx context.Context, path string, query url.Values, bearer string, dst any) (http.Header, error) {
	base := p.apiBase
	if base == "" {
		base = simklAPIBase
	}
	u, err := url.Parse(base + path)
	if err != nil {
		return nil, err
	}
	query = simklAPIQuery(query, p.clientID)
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Milo/1.0")
	req.Header.Set("simkl-api-key", p.clientID)
	req.Header.Set("Authorization", "Bearer "+bearer)
	client := p.client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("SIMKL request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var body struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body)
		return resp.Header.Clone(), providerHTTPError{status: resp.StatusCode, code: body.Error, retryAfter: resp.Header.Get("Retry-After")}
	}
	if err := decodeProviderJSON(resp.Body, dst); err != nil {
		return resp.Header.Clone(), errors.New("SIMKL returned invalid JSON")
	}
	return resp.Header.Clone(), nil
}

func (p *provider) postAPIJSON(ctx context.Context, path, bearer string, body, dst any) (http.Header, error) {
	base := p.apiBase
	if base == "" {
		base = simklAPIBase
	}
	u, err := url.Parse(base + path)
	if err != nil {
		return nil, err
	}
	u.RawQuery = simklAPIQuery(nil, p.clientID).Encode()
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(string(payload)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Milo/1.0")
	req.Header.Set("simkl-api-key", p.clientID)
	req.Header.Set("Authorization", "Bearer "+bearer)
	client := p.client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("SIMKL request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var response struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&response)
		return resp.Header.Clone(), providerHTTPError{status: resp.StatusCode, code: response.Error, retryAfter: resp.Header.Get("Retry-After")}
	}
	if dst != nil {
		if err := decodeProviderJSON(resp.Body, dst); err != nil {
			return resp.Header.Clone(), errors.New("SIMKL returned invalid JSON")
		}
	} else if _, err := io.Copy(io.Discard, io.LimitReader(resp.Body, maxProviderJSONBytes)); err != nil {
		return resp.Header.Clone(), err
	}
	return resp.Header.Clone(), nil
}

// SIMKL requires these identification parameters on every API request,
// including authenticated synchronization calls.
func simklAPIQuery(query url.Values, clientID string) url.Values {
	result := make(url.Values, len(query)+3)
	for key, values := range query {
		result[key] = append([]string(nil), values...)
	}
	result.Set("client_id", clientID)
	result.Set("app-name", "milo")
	result.Set("app-version", "1.0")
	return result
}

func (p *provider) revoke(ctx context.Context, token string) error {
	return p.postForm(ctx, p.endpoints.revoke, map[string]string{"token": token}, nil)
}

func (p *provider) getJSON(ctx context.Context, endpoint string, dst any, bearer string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Milo/1.0")
	req.Header.Set("simkl-api-key", p.clientID)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	return p.do(req, dst)
}

func (p *provider) postForm(ctx context.Context, endpoint string, values map[string]string, dst any) error {
	form := url.Values{}
	for key, value := range values {
		form.Set(key, value)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Milo/1.0")
	req.Header.Set("simkl-api-key", p.clientID)
	req.SetBasicAuth(p.clientID, p.secret)
	return p.do(req, dst)
}

func (p *provider) do(req *http.Request, dst any) error {
	client := p.client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("SIMKL request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var body struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body)
		return providerHTTPError{status: resp.StatusCode, code: body.Error}
	}
	if dst == nil {
		return nil
	}
	if err := decodeProviderJSON(resp.Body, dst); err != nil {
		return errors.New("SIMKL returned invalid JSON")
	}
	return nil
}

func decodeProviderJSON(body io.Reader, dst any) error {
	data, err := io.ReadAll(io.LimitReader(body, maxProviderJSONBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxProviderJSONBytes {
		return errors.New("SIMKL response exceeds size limit")
	}
	return json.Unmarshal(data, dst)
}

func hasRequiredScopes(scope string) bool {
	got := map[string]bool{}
	for _, item := range strings.Fields(scope) {
		got[item] = true
	}
	return got["media:read"] && got["media:write"]
}
