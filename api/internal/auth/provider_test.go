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

func TestLibraryProviderAcceptsDocumentedEmptyObjectAndRejectsMalformedBuckets(t *testing.T) {
	for name, body := range map[string]string{
		"null top level":   `null`,
		"null bucket":      `{"shows":null}`,
		"object bucket":    `{"shows":{}}`,
		"unexpected media": `{"movies":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, body)
			}))
			defer server.Close()
			p := &provider{client: server.Client(), apiBase: server.URL}
			if _, _, err := p.getLibraryItemsRequest(context.Background(), "token", "shows", nil); err == nil {
				t.Fatal("malformed provider response was accepted as an empty library")
			}
		})
	}

	for name, body := range map[string]string{"empty object": `{}`, "empty array": `{"shows":[]}`} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, body)
			}))
			defer server.Close()
			p := &provider{client: server.Client(), apiBase: server.URL}
			items, _, err := p.getLibraryItemsRequest(context.Background(), "token", "shows", nil)
			if err != nil || items == nil || len(items) != 0 {
				t.Fatalf("empty library = %#v, %v; want non-nil empty slice", items, err)
			}
		})
	}
}

func TestLibraryIDsEmptyObjectAndUnexpectedMedia(t *testing.T) {
	for name, body := range map[string]string{"empty object": `{}`, "wrong media": `{"shows":[]}`, "null bucket": `{"movies":null}`} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, body)
			}))
			defer server.Close()
			p := &provider{client: server.Client(), apiBase: server.URL}
			ids, _, err := p.getLibraryIDsRequest(context.Background(), "token", "movies", nil)
			if name == "empty object" {
				if err != nil || ids == nil || len(ids) != 0 {
					t.Fatalf("empty IDs = %#v, %v; want non-nil empty slice", ids, err)
				}
			} else if err == nil {
				t.Fatalf("malformed IDs response accepted: %s", body)
			}
		})
	}
}

func TestActivityCursorExplicitNullAndTimestamp(t *testing.T) {
	if cursor, err := activityCursor(libraryActivities{"all": []byte(`null`)}); err != nil || cursor != nil {
		t.Fatalf("null cursor = %v, %v; want nil, nil", cursor, err)
	}
	cursor, err := activityCursor(libraryActivities{"all": []byte(`"2026-12-03T00:00:00Z"`)})
	if err != nil || cursor == nil || !cursor.Equal(time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("timestamp cursor = %v, %v", cursor, err)
	}
	for name, activities := range map[string]libraryActivities{
		"missing": {"movies": []byte(`{}`)},
		"invalid": {"all": []byte(`"bad"`)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := activityCursor(activities); err == nil {
				t.Fatal("invalid cursor was accepted")
			}
		})
	}
}

func TestParseRetryAfterClampsBeforeDurationConversion(t *testing.T) {
	if got := parseRetryAfter("9223372036854775807", time.Now()); got != time.Hour {
		t.Fatalf("parseRetryAfter extreme integer = %s, want %s", got, time.Hour)
	}
}

func TestCatalogRequestsUseOfficialSearchShapeAndRequiredParameters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/tv" || r.URL.Query().Get("q") != "Example" || r.URL.Query().Get("client_id") != "client" || r.URL.Query().Get("app-name") != "milo" || r.URL.Query().Get("app-version") != "1.0" {
			t.Errorf("unexpected search URL: %s", r.URL.String())
		}
		if r.Header.Get("Authorization") != "Bearer access" || r.Header.Get("User-Agent") == "" {
			t.Errorf("missing provider authentication or User-Agent: %#v", r.Header)
		}
		w.Header().Set("X-Pagination-Page-Count", "1")
		fmt.Fprint(w, `[{"title":"Example Show","year":2024,"endpoint_type":"tv","ids":{"simkl_id":9123}}]`)
	}))
	defer server.Close()
	p := &provider{client: server.Client(), apiBase: server.URL, clientID: "client"}
	items, hasMore, err := p.searchTitles(context.Background(), "access", "show", "Example", 1, 20)
	if err != nil || hasMore || len(items) != 1 || items[0].ID != "9123" || items[0].Type != "show" {
		t.Fatalf("searchTitles() = %#v, %v, %v", items, hasMore, err)
	}
}
