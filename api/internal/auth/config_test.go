package auth

import "testing"

func TestConfigValidate(t *testing.T) {
	base := Config{
		ClientID:        "client",
		ClientSecret:    "secret",
		RedirectURL:     "https://milo.example/api/v1/auth/simkl/callback",
		TokenEncryptKey: "01234567890123456789012345678901",
		SetupCredential: "01234567890123456789012345678901",
	}
	tests := []struct {
		name       string
		config     Config
		requireSet bool
		wantErr    bool
	}{
		{name: "valid setup", config: base, requireSet: true},
		{name: "valid after setup", config: base},
		{name: "setup credential required", config: Config{ClientID: base.ClientID, ClientSecret: base.ClientSecret, RedirectURL: base.RedirectURL, TokenEncryptKey: base.TokenEncryptKey}, requireSet: true, wantErr: true},
		{name: "short encryption key", config: Config{ClientID: base.ClientID, ClientSecret: base.ClientSecret, RedirectURL: base.RedirectURL, TokenEncryptKey: "short"}, wantErr: true},
		{name: "http callback rejected", config: Config{ClientID: base.ClientID, ClientSecret: base.ClientSecret, RedirectURL: "http://milo.example/api/v1/auth/simkl/callback", TokenEncryptKey: base.TokenEncryptKey}, wantErr: true},
		{name: "callback suffix required", config: Config{ClientID: base.ClientID, ClientSecret: base.ClientSecret, RedirectURL: "https://milo.example/callback", TokenEncryptKey: base.TokenEncryptKey}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate(tt.requireSet)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestSpeechConfigValidate(t *testing.T) {
	base := Config{
		ClientID: "client", ClientSecret: "secret", RedirectURL: "https://milo.example/api/v1/auth/simkl/callback",
		TokenEncryptKey: "01234567890123456789012345678901",
	}
	tests := []struct {
		name string
		set  func(*Config)
		bad  bool
	}{
		{name: "disabled by default"},
		{name: "OpenAI", set: func(c *Config) { c.SpeechProvider, c.SpeechAPIKey = "openai", "key" }},
		{name: "Groq", set: func(c *Config) { c.SpeechProvider, c.SpeechAPIKey = "groq", "key" }},
		{name: "custom HTTPS", set: func(c *Config) {
			c.SpeechProvider, c.SpeechAPIKey, c.SpeechEndpoint, c.SpeechModel = "custom", "key", "https://speech.example/v1/transcriptions", "model"
		}},
		{name: "built-in requires key", set: func(c *Config) { c.SpeechProvider = "openai" }, bad: true},
		{name: "custom requires all fields", set: func(c *Config) { c.SpeechProvider = "custom" }, bad: true},
		{name: "custom HTTP rejected", set: func(c *Config) {
			c.SpeechProvider, c.SpeechAPIKey, c.SpeechEndpoint, c.SpeechModel = "custom", "key", "http://speech.example/transcribe", "model"
		}, bad: true},
		{name: "built-in override rejected", set: func(c *Config) {
			c.SpeechProvider, c.SpeechAPIKey, c.SpeechEndpoint = "groq", "key", "https://override.example"
		}, bad: true},
		{name: "unknown provider rejected", set: func(c *Config) { c.SpeechProvider = "fallback" }, bad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := base
			if tt.set != nil {
				tt.set(&config)
			}
			err := config.ValidateBase()
			if (err != nil) != tt.bad {
				t.Fatalf("ValidateBase() error = %v, wantErr %v", err, tt.bad)
			}
		})
	}
}
