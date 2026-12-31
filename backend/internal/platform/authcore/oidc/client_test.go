package oidc

import (
	"context"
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

func TestClient_PendingLoginsBoundedFIFOEviction(t *testing.T) {
	c, _ := newFakeIdPClient()
	c.maxStates = 4

	var states []string
	for i := 0; i < 6; i++ {
		_, st, err := c.BeginLogin(t.Context(), "https://acme.example.com/login", "acme")
		if err != nil {
			t.Fatalf("BeginLogin %d: %v", i, err)
		}
		states = append(states, st)
	}

	c.mu.Lock()
	mapLen := len(c.states)
	orderLen := c.stateOrder.Len()
	_, hasFirst := c.states[states[0]]
	_, hasSecond := c.states[states[1]]
	_, hasThird := c.states[states[2]]
	_, hasSixth := c.states[states[5]]
	c.mu.Unlock()

	if mapLen != 4 || orderLen != 4 {
		t.Fatalf("expected states map and FIFO list capped at 4, got map=%d list=%d", mapLen, orderLen)
	}
	if hasFirst || hasSecond {
		t.Fatalf("expected oldest 2 states to be evicted (hasFirst=%v hasSecond=%v)", hasFirst, hasSecond)
	}
	if !hasThird || !hasSixth {
		t.Fatalf("expected newest 4 states to remain present (hasThird=%v hasSixth=%v)", hasThird, hasSixth)
	}
}

type blockingDiscoveryTransport struct {
	base    http.RoundTripper
	started chan struct{}
	release chan struct{}
	once    sync.Once
	mu      sync.Mutex
	calls   int
}

func (b *blockingDiscoveryTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Path == "/.well-known/openid-configuration" {
		b.mu.Lock()
		b.calls++
		b.mu.Unlock()
		b.once.Do(func() { close(b.started) })
		<-b.release
	}
	return b.base.RoundTrip(r)
}

func TestClient_DiscoveryRunsOutsideMutexAndCoalesces(t *testing.T) {
	idp := &fakeIdP{}
	transport := &blockingDiscoveryTransport{
		base:    idp,
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	c := NewClient(Config{Issuer: "https://idp.test", ClientID: "app", ClientSecret: "secret"})
	c.httpClient = &http.Client{Transport: transport}

	const concurrency = 8
	var wg sync.WaitGroup
	errs := make(chan error, concurrency)
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, _, err := c.BeginLogin(t.Context(), fmt.Sprintf("https://t%d.example.com/cb", idx), "")
			if err != nil {
				errs <- err
			}
		}(i)
	}

	// Wait until outbound HTTPS discovery is actively in flight.
	<-transport.started

	// Prove c.mu is NOT held while discovery is blocked on outbound network I/O.
	lockDone := make(chan struct{})
	go func() {
		c.mu.Lock()
		c.mu.Unlock() //nolint:staticcheck // SA2001: proves c.mu is not held across discovery
		close(lockDone)
	}()
	select {
	case <-lockDone:
	case <-time.After(500 * time.Millisecond):
		close(transport.release)
		t.Fatal("c.mu was held across outbound OIDC discovery")
	}

	// Unblock discovery and verify all concurrent BeginLogin callers succeed via 1 singleflight call.
	close(transport.release)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("BeginLogin failed: %v", err)
	}

	transport.mu.Lock()
	discoveryCalls := transport.calls
	transport.mu.Unlock()
	if discoveryCalls != 1 {
		t.Fatalf("expected 1 coalesced discovery call, got %d", discoveryCalls)
	}
}

func TestClient_ExchangeForWorkspace_EnforcesStateBinding(t *testing.T) {
	c, idp := newFakeIdPClient()

	// Workspace mismatch is rejected before calling the token endpoint.
	_, state, err := c.BeginLogin(t.Context(), "https://acme.example.com/login", "acme")
	if err != nil {
		t.Fatalf("BeginLogin: %v", err)
	}
	if _, err := c.ExchangeForWorkspace(t.Context(), state, "code-1", "other"); err == nil || !strings.Contains(err.Error(), "tenant_workspace") {
		t.Fatalf("expected tenant_workspace mismatch error, got %v", err)
	}
	if idp.requested("POST /token") {
		t.Fatal("token endpoint must not be called when state workspace does not match")
	}

	// Issuer/client_id mismatch via shared state store is rejected before calling the token endpoint.
	srv := miniredisStore(t)
	clientA := NewClient(Config{Issuer: "https://idp-a.test", ClientID: "app-a", ClientSecret: "s"}).WithStateStore(srv)
	clientA.httpClient = &http.Client{Transport: idp}
	if err := srv.Put(t.Context(), "st-issuer", PendingState{
		RedirectURI: "https://acme.example.com/login", TenantWorkspace: "acme",
		Issuer: "https://idp-b.test", ClientID: "app-a", Nonce: "n", ExpiresAt: time.Now().Add(time.Minute),
	}, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := clientA.ExchangeForWorkspace(t.Context(), "st-issuer", "code-1", "acme"); err == nil || !strings.Contains(err.Error(), "issuer") {
		t.Fatalf("expected issuer mismatch error, got %v", err)
	}
	if err := srv.Put(t.Context(), "st-client", PendingState{
		RedirectURI: "https://acme.example.com/login", TenantWorkspace: "acme",
		Issuer: "https://idp-a.test", ClientID: "app-b", Nonce: "n", ExpiresAt: time.Now().Add(time.Minute),
	}, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := clientA.ExchangeForWorkspace(t.Context(), "st-client", "code-1", "acme"); err == nil || !strings.Contains(err.Error(), "client_id") {
		t.Fatalf("expected client_id mismatch error, got %v", err)
	}
	if idp.requested("POST /token") {
		t.Fatal("token endpoint must not be called on issuer or client_id mismatch")
	}
}

type memStateStore struct {
	mu sync.Mutex
	m  map[string]PendingState
}

func miniredisStore(t *testing.T) *memStateStore {
	t.Helper()
	return &memStateStore{m: make(map[string]PendingState)}
}

func (s *memStateStore) Put(_ context.Context, state string, pending PendingState, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[state] = pending
	return nil
}

func (s *memStateStore) Consume(_ context.Context, state string) (PendingState, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.m[state]
	delete(s.m, state)
	return p, ok, nil
}
