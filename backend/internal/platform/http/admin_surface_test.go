package http

import (
	"net/http/httptest"
	"testing"
)

func TestPlatformAdminLoginRedirectURL(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		host string
		want string
	}{
		{
			name: "localhost dev",
			host: "localhost:5173",
			want: "http://admin.localhost:5173/platform/Login",
		},
		{
			name: "tenant subdomain",
			host: "acme.example.com:443",
			want: "http://admin.example.com:443/platform/Login",
		},
		{
			name: "app localhost",
			host: "app.localhost:5173",
			want: "http://admin.localhost:5173/platform/Login",
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest("POST", "/auth/login", nil)
			req.Host = tc.host
			if got := PlatformAdminLoginRedirectURL(req); got != tc.want {
				t.Fatalf("PlatformAdminLoginRedirectURL()=%q want %q", got, tc.want)
			}
		})
	}
}

func TestIsAdminLoginSurface(t *testing.T) {
	t.Parallel()
	cases := []struct {
		host string
		want bool
	}{
		{host: "admin.localhost:5173", want: true},
		{host: "admin.example.com", want: true},
		{host: "localhost:5173", want: false},
		{host: "acme.example.com", want: false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.host, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest("GET", "/", nil)
			req.Host = tc.host
			if got := IsAdminLoginSurface(req); got != tc.want {
				t.Fatalf("IsAdminLoginSurface(%q)=%v want %v", tc.host, got, tc.want)
			}
		})
	}
}

func TestIsAdminLoginSurface_ProxiedDevHost(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest("POST", "/auth/login", nil)
	req.Host = "127.0.0.1:8080"
	req.Header.Set("X-Forwarded-Host", "admin.localhost:5173")
	if !IsAdminLoginSurface(req) {
		t.Fatal("expected admin surface via X-Forwarded-Host on loopback proxy")
	}
}

func TestIsAdminLoginSurface_RejectsSpoofedForwardedHost(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest("POST", "/auth/login", nil)
	req.Host = "acme.example.com:443"
	req.Header.Set("X-Forwarded-Host", "admin.localhost:5173")
	if IsAdminLoginSurface(req) {
		t.Fatal("must not trust X-Forwarded-Host when direct Host is not loopback")
	}
}

// In production the console page (admin.example.com) calls the API on another
// host (api.example.com): the page's Origin names the surface, not the API host.
func TestIsAdminLoginSurface_CrossOriginAPIUsesThePageOrigin(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, host, origin string
		want               bool
	}{
		{"console page calling the API host", "api.example.com", "https://admin.example.com", true},
		{"workspace page calling the API host", "api.example.com", "https://acme.example.com", false},
		{"workspace page calling the admin host", "admin.example.com", "https://acme.example.com", false},
		{"no origin falls back to the request host", "api.example.com", "", false},
		{"opaque origin falls back to the request host", "admin.example.com", "null", true},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest("POST", "/api/v1/public/auth/login", nil)
			req.Host = tc.host
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if got := IsAdminLoginSurface(req); got != tc.want {
				t.Fatalf("IsAdminLoginSurface(host=%q origin=%q)=%v want %v", tc.host, tc.origin, got, tc.want)
			}
		})
	}
}
