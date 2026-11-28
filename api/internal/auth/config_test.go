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
