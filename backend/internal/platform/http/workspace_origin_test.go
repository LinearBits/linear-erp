package http

import "testing"

func TestWorkspaceOrigin(t *testing.T) {
	tests := []struct {
		name, appBaseURL, baseDomain, host, want string
	}{
		{"production", "https://app.erpescape.com", "erpescape.com", "nile", "https://nile.erpescape.com"},
		{"domain from app address", "https://app.erpescape.com", "", "nile", "https://nile.erpescape.com"},
		{"local with port", "http://localhost:5173", "localhost", "nile", "http://nile.localhost:5173"},
		{"host is case-folded", "http://localhost:5173", "localhost", " Nile ", "http://nile.localhost:5173"},
		{"full host kept", "https://app.erpescape.com", "erpescape.com", "shop.example.com", "https://shop.example.com"},
		{"no host", "https://app.erpescape.com", "erpescape.com", "", ""},
		{"no app address", "", "erpescape.com", "nile", ""},
		{"single origin mount", "https://linearbits.com/erp", "localhost", "nile", "https://linearbits.com/erp"},
		{"single origin mount, trailing slash", "https://linearbits.com/erp/", "", "nile", "https://linearbits.com/erp"},
		{"single origin mount, local port", "http://localhost:5173/erp", "localhost", "Nile", "http://localhost:5173/erp"},
		{"single origin mount, no host", "https://linearbits.com/erp", "", "", ""},
		{"root path is not a mount", "https://app.erpescape.com/", "erpescape.com", "nile", "https://nile.erpescape.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := WorkspaceOrigin(tt.appBaseURL, tt.baseDomain, tt.host); got != tt.want {
				t.Fatalf("WorkspaceOrigin(%q, %q, %q) = %q, want %q", tt.appBaseURL, tt.baseDomain, tt.host, got, tt.want)
			}
		})
	}
}

func TestTenantBaseDomain(t *testing.T) {
	for in, want := range map[string]string{
		"https://app.erpescape.com": "erpescape.com",
		"https://erpescape.com":     "erpescape.com",
		"http://localhost:5173":     "localhost",
		"":                          "",
	} {
		if got := TenantBaseDomain(in); got != want {
			t.Fatalf("TenantBaseDomain(%q) = %q, want %q", in, got, want)
		}
	}
}
