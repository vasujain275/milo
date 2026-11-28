//go:build integration

package auth

import (
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"os"
	"time"
)

// NewHandlerForTest is available only in integration-tag builds so fixture URLs
// cannot be selected by a production binary.
func NewHandlerForTest(db *sql.DB, config Config, origin, browserOrigin, caFile string) (*Handler, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("test provider origin must be a bare HTTPS origin")
	}
	browser, err := url.Parse(browserOrigin)
	if err != nil || browser.Scheme != "https" || browser.Host == "" || browser.Path != "" || browser.RawQuery != "" || browser.Fragment != "" {
		return nil, errors.New("test browser origin must be a bare HTTPS origin")
	}
	pem, err := os.ReadFile(caFile)
	if err != nil {
		return nil, errors.New("read test provider CA")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, errors.New("test provider CA is invalid")
	}
	h, err := NewHandler(db, config)
	if err != nil {
		return nil, err
	}
	h.provider.endpoints = providerEndpoints{
		authorize: browserOrigin + "/oauth/authorize",
		token:     origin + "/oauth/token",
		settings:  origin + "/users/settings",
		revoke:    origin + "/oauth/revoke",
	}
	h.provider.apiBase = origin
	h.provider.client = &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}},
	}
	return h, nil
}
