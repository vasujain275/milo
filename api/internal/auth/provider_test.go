package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestAuthorizationURLUsesPKCEAndExactRedirect(t *testing.T) {
	p := &provider{clientID: "client", redirect: "https://milo.example/api/v1/auth/simkl/callback", endpoints: providerEndpoints{authorize: "https://simkl.com/oauth2/authorize"}}
	got, err := p.authorizationURL("opaque-state", "challenge")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Scheme != "https" || u.Host != "simkl.com" || u.Path != "/oauth2/authorize" || q.Get("redirect_uri") != p.redirect || q.Get("state") != "opaque-state" || q.Get("code_challenge") != "challenge" || q.Get("code_challenge_method") != "S256" || q.Get("scope") != simklScopes {
		t.Fatalf("unexpected authorization URL: %s", got)
	}
}

func TestExchangeRequiresBothScopesAndSendsBasicCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "client" || pass != "secret" {
			t.Errorf("Basic auth = (%q,%q,%v), want configured client credentials", user, pass, ok)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		if r.Form.Get("grant_type") != "authorization_code" || r.Form.Get("code_verifier") != "verifier" || r.Form.Get("redirect_uri") != "https://milo.example/api/v1/auth/simkl/callback" {
			t.Errorf("unexpected form: %v", r.Form)
		}
		fmt.Fprint(w, `{"access_token":"access","refresh_token":"refresh","expires_in":3600,"scope":"media:read media:write"}`)
	}))
	defer server.Close()
	p := &provider{client: server.Client(), clientID: "client", secret: "secret", redirect: "https://milo.example/api/v1/auth/simkl/callback", endpoints: providerEndpoints{token: server.URL}}
	token, err := p.exchange(context.Background(), "code", "verifier")
	if err != nil || token.AccessToken != "access" || token.RefreshToken != "refresh" || token.ExpiresIn != 3600 {
		t.Fatalf("exchange() = %#v, %v", token, err)
	}
	if !hasRequiredScopes("media:read media:write extra") || hasRequiredScopes("media:read") {
		t.Fatal("required scope validation is incorrect")
	}
}

func TestProviderUnauthorizedRecognizesInvalidGrant(t *testing.T) {
	if !isProviderUnauthorized(providerHTTPError{status: http.StatusBadRequest, code: "invalid_grant"}) {
		t.Fatal("HTTP 400 invalid_grant must invalidate provider authorization")
	}
	if isProviderUnauthorized(providerHTTPError{status: http.StatusBadRequest, code: "temporarily_unavailable"}) {
		t.Fatal("transient provider 400 must not be treated as revoked authorization")
	}
	if !isProviderUnauthorized(providerHTTPError{status: http.StatusUnauthorized}) {
		t.Fatal("HTTP 401 must invalidate provider authorization")
	}
}

func TestDecodeProviderJSONRejectsOversizedPayload(t *testing.T) {
	body := strings.NewReader(strings.Repeat(" ", maxProviderJSONBytes+1))
	var result map[string]any
	if err := decodeProviderJSON(body, &result); err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("decodeProviderJSON oversized body error = %v", err)
	}
}

func TestLibraryProviderRejectsExcessItemsInSingleResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"shows":[`)
		for i := 0; i <= maxLibraryItemsPerRequest; i++ {
			if i > 0 {
				fmt.Fprint(w, ",")
			}
			fmt.Fprint(w, "null")
		}
		fmt.Fprint(w, `]}`)
	}))
	defer server.Close()
	p := &provider{client: server.Client(), apiBase: server.URL}
	if _, _, err := p.getLibraryItemsRequest(context.Background(), "token", "shows", nil); err == nil || !strings.Contains(err.Error(), "item limit") {
		t.Fatalf("getLibraryItemsRequest excessive item error = %v", err)
	}
}

func TestParseRetryAfterClampsBeforeDurationConversion(t *testing.T) {
	if got := parseRetryAfter("9223372036854775807", time.Now()); got != time.Hour {
		t.Fatalf("parseRetryAfter extreme integer = %s, want %s", got, time.Hour)
	}
}
