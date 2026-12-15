package oidc

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestConfig_Enabled(t *testing.T) {
	c := Config{Issuer: "https://idp.example.com", ClientID: "app", ClientSecret: "secret"}
	if !c.Enabled() {
		t.Fatal("expected enabled")
	}
	empty := Config{}
	if empty.Enabled() {
		t.Fatal("expected disabled for empty config")
	}
}

func TestConfig_Label(t *testing.T) {
	empty := Config{}
	if empty.Label() != "SSO" {
		t.Fatal("default label")
	}
	custom := Config{ProviderLabel: "Company SSO"}
	if custom.Label() != "Company SSO" {
		t.Fatal("custom label")
	}
}

func TestClient_BeginLoginRequiresRedirect(t *testing.T) {
	c := NewClient(Config{
		Issuer:       "https://example.com",
		ClientID:     "x",
		ClientSecret: "y",
	})
	_, _, err := c.BeginLogin(t.Context(), "", "")
	if err == nil {
		t.Fatal("expected error for empty redirect_uri")
	}
}

func TestClient_ExchangeInvalidState(t *testing.T) {
	c := NewClient(Config{
		Issuer:       "https://example.com",
		ClientID:     "x",
		ClientSecret: "y",
	})
	_, err := c.Exchange(t.Context(), "bad-state", "code")
	if err == nil {
		t.Fatal("expected error for unknown state")
	}
}

func TestClient_StateExpiry(t *testing.T) {
	c := NewClient(Config{})
	c.states["stale"] = pendingLogin{expiresAt: time.Now().Add(-time.Minute)}
	c.pruneLocked(time.Now())
	if _, ok := c.states["stale"]; ok {
		t.Fatal("expected stale state to be pruned")
	}
}

func TestEmailVerified(t *testing.T) {
	yes, no := true, false
	cases := []struct {
		name  string
		claim *bool
		trust bool
		want  bool
	}{
		{"asserted verified", &yes, false, true},
		{"claim omitted, provider not trusted", nil, false, false},
		{"claim omitted, provider trusted (Entra ID)", nil, true, true},
		{"asserted unverified stays unverified when trusted", &no, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := emailVerified(tc.claim, tc.trust); got != tc.want {
				t.Fatalf("emailVerified = %v, want %v", got, tc.want)
			}
		})
	}
}

// fakeIdP serves a provider's discovery document and token endpoint in memory
// and records the paths requested through it.
type fakeIdP struct {
	mu    sync.Mutex
	paths []string
}

func (f *fakeIdP) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.paths = append(f.paths, r.Method+" "+r.URL.Path)
	f.mu.Unlock()
	body := `{}`
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		body = `{"issuer":"https://idp.test","authorization_endpoint":"https://idp.test/authorize",` +
			`"token_endpoint":"https://idp.test/token","jwks_uri":"https://idp.test/keys",` +
			`"id_token_signing_alg_values_supported":["RS256"]}`
	case "/token":
		body = `{"access_token":"at","token_type":"Bearer"}`
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    r,
	}, nil
}

func (f *fakeIdP) requested(path string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.paths, path)
}

func newFakeIdPClient() (*Client, *fakeIdP) {
	idp := &fakeIdP{}
	c := NewClient(Config{Issuer: "https://idp.test", ClientID: "app", ClientSecret: "secret"})
	c.httpClient = &http.Client{Transport: idp}
	return c, idp
}

// The token endpoint is named by the (tenant-configured) provider's discovery
// document. The code exchange used the default HTTP client for it, which has
// no SSRF protection; it must use the client's own hardened HTTP client.
func TestClient_ExchangeCallsTokenEndpointThroughTheClientTransport(t *testing.T) {
	c, idp := newFakeIdPClient()
	_, state, err := c.BeginLogin(t.Context(), "https://acme.example.com/login", "acme")
	if err != nil {
		t.Fatalf("BeginLogin: %v", err)
	}
	_, err = c.Exchange(t.Context(), state, "code-1")
	if err == nil || !strings.Contains(err.Error(), "missing id_token") {
		t.Fatalf("Exchange error = %v, want the token response to be read (missing id_token)", err)
	}
	if !idp.requested("POST /token") {
		t.Fatalf("token endpoint was not called through the client's transport: %v", idp.paths)
	}
}

// Every tenant host has its own redirect URI; a login must not pick up the URI
// of another login that starts at the same moment.
func TestClient_ConcurrentLoginsKeepTheirRedirectURI(t *testing.T) {
	c, _ := newFakeIdPClient()
	if _, _, err := c.BeginLogin(t.Context(), "https://warmup.example.com/login", ""); err != nil {
		t.Fatalf("BeginLogin: %v", err)
	}
	var wg sync.WaitGroup
	errs := make(chan string, 400)
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			redirect := fmt.Sprintf("https://tenant-%d.example.com/login", i)
			for range 50 {
				authURL, _, err := c.BeginLogin(t.Context(), redirect, "")
				if err != nil {
					errs <- err.Error()
					return
				}
				u, _ := url.Parse(authURL)
				if got := u.Query().Get("redirect_uri"); got != redirect {
					errs <- fmt.Sprintf("redirect_uri = %q, want %q", got, redirect)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
}
