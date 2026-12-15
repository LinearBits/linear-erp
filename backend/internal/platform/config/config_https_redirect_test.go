package config

import "testing"

func TestHTTPSRedirectEnabled(t *testing.T) {
	tests := []struct {
		name     string
		appEnv   Env
		redirect string
		want     bool
	}{
		{"auto in production redirects", "production", "auto", true},
		{"auto in development does not", "development", "auto", false},
		{"unset behaves as auto in production", "production", "", true},
		{"unset behaves as auto in development", "development", "", false},
		{"off wins over production", "production", "off", false},
		{"off accepts false", "production", "false", false},
		{"on wins over development", "development", "on", true},
		{"on accepts true", "development", "true", true},
		{"unknown value falls back to auto", "production", "maybe", true},
		{"value is case and space insensitive", "production", "  OFF  ", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Config{AppEnv: tt.appEnv, HTTPSRedirect: tt.redirect}
			if got := cfg.HTTPSRedirectEnabled(); got != tt.want {
				t.Fatalf("HTTPSRedirectEnabled() = %v, want %v", got, tt.want)
			}
		})
	}
}
