package credentials

import (
	"net/url"
	"testing"
)

func TestResolveEmailAppBaseURL(t *testing.T) {
	cors := []string{"http://localhost:5173", "https://*.linearbits.com"}
	server := "https://app.linearbits.com"

	t.Run("uses validated client origin", func(t *testing.T) {
		got := resolveEmailAppBaseURL("http://localhost:5173", server, cors)
		if got != "http://localhost:5173" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("rejects untrusted client origin", func(t *testing.T) {
		got := resolveEmailAppBaseURL("https://evil.example.com", server, cors)
		if got != server {
			t.Fatalf("got %q want %q", got, server)
		}
	})

	t.Run("falls back when client origin empty", func(t *testing.T) {
		got := resolveEmailAppBaseURL("", "http://localhost:5173/", cors)
		if got != "http://localhost:5173" {
			t.Fatalf("got %q", got)
		}
	})

	for _, bad := range []string{
		"https://user@acme.linearbits.com",
		"https://acme.linearbits.com/evil",
		"https://acme.linearbits.com?next=https://evil.com",
		"https://acme.linearbits.com#frag",
		"https://evil.com\\@acme.linearbits.com",
	} {
		t.Run("rejects "+bad, func(t *testing.T) {
			if got := resolveEmailAppBaseURL(bad, server, cors); got != server {
				t.Fatalf("resolveEmailAppBaseURL(%q) = %q, want %q", bad, got, server)
			}
		})
	}
}

func TestResolveEmailAppBaseURL_InResetLink(t *testing.T) {
	base := resolveEmailAppBaseURL(
		"http://localhost:5173",
		"https://app.example.com",
		[]string{"http://localhost:5173"},
	)
	resetURL := base + "/reset-password?token=abc"
	u, err := url.Parse(resetURL)
	if err != nil || u.Host != "localhost:5173" {
		t.Fatalf("url=%q err=%v", resetURL, err)
	}
}
