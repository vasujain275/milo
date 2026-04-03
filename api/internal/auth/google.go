package auth

import (
	"context"

	"github.com/coreos/go-oidc/v3/oidc"
)

// GoogleVerifier wraps OIDC verification for Google ID tokens
type GoogleVerifier struct {
	verifier *oidc.IDTokenVerifier
}

// NewGoogleVerifier creates a verifier for Google ID tokens
// NOTE: Create once at startup and reuse (caches JWKS)
func NewGoogleVerifier(ctx context.Context, clientID string) (*GoogleVerifier, error) {
	provider, err := oidc.NewProvider(ctx, "https://accounts.google.com")
	if err != nil {
		return nil, err
	}

	verifier := provider.Verifier(&oidc.Config{
		ClientID: clientID,
	})

	return &GoogleVerifier{verifier: verifier}, nil
}

// Verify validates a Google ID token and extracts user claims
func (v *GoogleVerifier) Verify(ctx context.Context, rawIDToken string) (*GoogleUser, error) {
	idToken, err := v.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return nil, ErrInvalidGoogleToken
	}

	var user GoogleUser
	if err := idToken.Claims(&user); err != nil {
		return nil, ErrInvalidGoogleToken
	}

	// IMPORTANT: Require verified email
	if !user.EmailVerified {
		return nil, ErrEmailNotVerified
	}

	return &user, nil
}
