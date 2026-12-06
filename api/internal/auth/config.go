package auth

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/vasujain275/milo/internal/conversation/model"
)

var simklAppVersion = "dev"

type Config struct {
	ClientID                    string
	ClientSecret                string
	RedirectURL                 string
	TokenEncryptKey             string
	SetupCredential             string
	SpeechProvider              string
	SpeechAPIKey                string
	SpeechEndpoint              string
	SpeechModel                 string
	ConversationProvider        string
	ConversationAPIKey          string
	ConversationEndpoint        string
	ConversationModel           string
	AIWorkflowsEnabled          bool
	TonightAIEnabled            bool
	RecommendationRankerEnabled bool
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
	if err := c.validateSpeech(); err != nil {
		return fmt.Errorf("speech configuration: %w", err)
	}
	if err := (model.Config{Provider: c.ConversationProvider, APIKey: c.ConversationAPIKey, Endpoint: c.ConversationEndpoint, Model: c.ConversationModel}).Validate(); err != nil {
		return fmt.Errorf("conversation configuration: %w", err)
	}
	return nil
}

func (c Config) validateSpeech() error {
	provider := strings.TrimSpace(c.SpeechProvider)
	if provider == "" || provider == "disabled" {
		if strings.TrimSpace(c.SpeechEndpoint) != "" || strings.TrimSpace(c.SpeechModel) != "" {
			return errors.New("SPEECH_ENDPOINT and SPEECH_MODEL require SPEECH_PROVIDER=custom")
		}
		return nil
	}
	switch provider {
	case "openai", "groq":
		if strings.TrimSpace(c.SpeechAPIKey) == "" {
			return errors.New("SPEECH_API_KEY is required when speech is enabled")
		}
		if strings.TrimSpace(c.SpeechEndpoint) != "" || strings.TrimSpace(c.SpeechModel) != "" {
			return errors.New("SPEECH_ENDPOINT and SPEECH_MODEL are only valid with SPEECH_PROVIDER=custom")
		}
	case "custom":
		if strings.TrimSpace(c.SpeechAPIKey) == "" || strings.TrimSpace(c.SpeechEndpoint) == "" || strings.TrimSpace(c.SpeechModel) == "" {
			return errors.New("SPEECH_API_KEY, SPEECH_ENDPOINT, and SPEECH_MODEL are required for custom speech")
		}
		u, err := url.Parse(strings.TrimSpace(c.SpeechEndpoint))
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("SPEECH_ENDPOINT must be an HTTPS URL without credentials, query, or fragment")
		}
	default:
		return errors.New("SPEECH_PROVIDER must be disabled, openai, groq, or custom")
	}
	return nil
}
