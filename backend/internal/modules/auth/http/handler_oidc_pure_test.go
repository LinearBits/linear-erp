package authhttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	oidcclient "github.com/LinearBits/linear-erp/internal/platform/authcore/oidc"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestValidateRedirectURIOrigin(t *testing.T) {
	t.Parallel()
	allowed := []string{"https://app.example.com", "https://*.tenant.example.com"}
	if err := validateRedirectURIOrigin("https://app.example.com/callback", allowed); err != nil {
		t.Fatalf("exact match: %v", err)
	}
	if err := validateRedirectURIOrigin("https://shop.tenant.example.com/oauth", allowed); err != nil {
		t.Fatalf("wildcard match: %v", err)
	}
	if err := validateRedirectURIOrigin("not-a-url", allowed); err == nil {
		t.Fatal("expected error for invalid URL")
	}
	if err := validateRedirectURIOrigin("https://evil.example/cb", allowed); err == nil {
		t.Fatal("expected error for disallowed origin")
	}
	if err := validateRedirectURIOrigin("https://app.example.com/callback", nil); err == nil {
		t.Fatal("expected error for empty allowlist")
	}
	if err := validateRedirectURIOrigin("https://evil.example@app.example.com/callback", allowed); err == nil {
		t.Fatal("expected error for userinfo in redirect_uri")
	}
	if err := validateRedirectURIOrigin("javascript://app.example.com/%0aalert(1)", allowed); err == nil {
		t.Fatal("expected error for non-http(s) scheme in redirect_uri")
	}
}

func TestEmailDomainAllowed_AuthHTTP(t *testing.T) {
	t.Parallel()
	if !emailDomainAllowed("user@Example.com", []string{"example.com"}) {
		t.Fatal("expected domain match")
	}
	if emailDomainAllowed("user@Example.com", nil) != true {
		t.Fatal("empty allowlist should allow all")
	}
	if emailDomainAllowed("bad-email", []string{"example.com"}) {
		t.Fatal("expected false for malformed email")
	}
	if emailDomainAllowed("user@other.com", []string{"example.com"}) {
		t.Fatal("expected false for wrong domain")
	}
}

type fixedTenantOIDC struct {
	cfg *plugincaps.TenantOIDCRuntimeConfig
}

func (f *fixedTenantOIDC) LoadTenantOIDCForHost(context.Context, string) (*plugincaps.TenantOIDCRuntimeConfig, error) {
	return f.cfg, nil
}

// The authorization redirect and its callback are two requests. The client
// keeps the pending login state in memory, so both must get the same client
// for a tenant's OIDC setting or the callback never finds its state.
func TestResolveOIDCClient_TenantClientIsKeptBetweenRequests(t *testing.T) {
	t.Parallel()
	loader := &fixedTenantOIDC{cfg: &plugincaps.TenantOIDCRuntimeConfig{
		Issuer: "https://idp.acme.example", ClientID: "acme-app", ClientSecret: "secret-1",
	}}
	h := NewAuthHandler(Deps{}, nil, nil).WithTenantOIDCLoader(loader)
	ctx := context.Background()

	begin := h.resolveOIDCClient(ctx, "acme.localhost")
	if begin == nil {
		t.Fatal("no client for a workspace with OIDC configured")
	}
	if callback := h.resolveOIDCClient(ctx, "acme.localhost"); callback != begin {
		t.Fatal("the callback got a different client than the one that issued the login state")
	}

	// A changed setting must not keep using the old client.
	loader.cfg = &plugincaps.TenantOIDCRuntimeConfig{
		Issuer: "https://idp.acme.example", ClientID: "acme-app", ClientSecret: "secret-2",
	}
	if rotated := h.resolveOIDCClient(ctx, "acme.localhost"); rotated == nil || rotated == begin {
		t.Fatal("a changed OIDC setting kept the previous client")
	}
}

// A tenant with its own IdP must be offered SSO on its login page even when
// the platform has none; a page that names no workspace is not.
func TestHandlePublicSettings_OffersTheWorkspaceIdP(t *testing.T) {
	t.Parallel()
	h := NewAuthHandler(Deps{}, nil, nil).WithTenantOIDCLoader(&fixedTenantOIDC{cfg: &plugincaps.TenantOIDCRuntimeConfig{
		Issuer: "https://idp.acme.example", ClientID: "acme-app", ClientSecret: "secret", ProviderLabel: "Acme SSO",
	}})
	settings := func(hint string) map[string]any {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		if hint != "" {
			req.Header.Set("X-Tenant-Hint", hint)
		}
		w := httptest.NewRecorder()
		h.HandlePublicSettings(w, req)
		var wrap struct {
			Data struct {
				AuthMethod string         `json:"auth_method"`
				Features   map[string]any `json:"features"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &wrap); err != nil {
			t.Fatal(err)
		}
		wrap.Data.Features["auth_method"] = wrap.Data.AuthMethod
		return wrap.Data.Features
	}

	if got := settings("acme"); got["oidc_enabled"] != true || got["oidc_provider_label"] != "Acme SSO" || got["auth_method"] != "email_password,oidc" {
		t.Fatalf("workspace with its own IdP: %v", got)
	}
	if got := settings(""); got["oidc_enabled"] != false || got["auth_method"] != "email_password" {
		t.Fatalf("no workspace named and no platform IdP: %v", got)
	}
}

func TestTenantOIDCClient_BoundedLRUEviction(t *testing.T) {
	t.Parallel()
	h := NewAuthHandler(Deps{}, nil, nil)
	h.tenantOIDCCap = 3
	cfg := func(n int) oidcclient.Config {
		return oidcclient.Config{
			Issuer:       fmt.Sprintf("https://idp-%d.example.com", n),
			ClientID:     "client",
			ClientSecret: "secret",
		}
	}

	c1 := h.tenantOIDCClient(cfg(1))
	c2 := h.tenantOIDCClient(cfg(2))
	_ = h.tenantOIDCClient(cfg(3))

	// Touch cfg(1) so cfg(2) becomes the least-recently-used entry.
	if got := h.tenantOIDCClient(cfg(1)); got != c1 {
		t.Fatal("expected cached client for cfg(1)")
	}

	// Inserting cfg(4) must evict cfg(2) while retaining cfg(1) and cfg(3).
	_ = h.tenantOIDCClient(cfg(4))

	if len(h.tenantOIDCClients) != 3 || h.tenantOIDCOrder.Len() != 3 {
		t.Fatalf("expected LRU cache bounded at 3, got map=%d list=%d", len(h.tenantOIDCClients), h.tenantOIDCOrder.Len())
	}
	if got := h.tenantOIDCClient(cfg(1)); got != c1 {
		t.Fatal("expected MRU cfg(1) to survive eviction")
	}
	if got := h.tenantOIDCClient(cfg(2)); got == c2 {
		t.Fatal("expected LRU cfg(2) to have been evicted and recreated")
	}
}
