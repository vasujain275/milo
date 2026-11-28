package auth

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

type Config struct {
	ClientID        string
	ClientSecret    string
	RedirectURL     string
	TokenEncryptKey string
	SetupCredential string
}

func (c Config) Validate(requireSetup bool) error {
	if strings.TrimSpace(c.ClientID) == "" || strings.TrimSpace(c.ClientSecret) == "" || strings.TrimSpace(c.TokenEncryptKey) == "" {
		return errors.New("SIMKL_CLIENT_ID, SIMKL_CLIENT_SECRET, and SIMKL_TOKEN_ENCRYPTION_KEY are required")
	}
	if len(c.TokenEncryptKey) < 32 {
		return errors.New("SIMKL_TOKEN_ENCRYPTION_KEY must contain at least 32 bytes")
	}
	u, err := url.Parse(c.RedirectURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !strings.HasSuffix(u.Path, "/api/v1/auth/simkl/callback") {
		return errors.New("SIMKL_REDIRECT_URL must be the exact public HTTPS /api/v1/auth/simkl/callback URL")
	}
	if requireSetup && len(c.SetupCredential) < 32 {
		return errors.New("SIMKL_SETUP_CREDENTIAL must contain at least 32 bytes until the first admin is claimed")
	}
	return nil
}

func (c Config) ValidateBase() error {
	if err := c.Validate(false); err != nil {
		return fmt.Errorf("auth configuration: %w", err)
	}
	return nil
}
