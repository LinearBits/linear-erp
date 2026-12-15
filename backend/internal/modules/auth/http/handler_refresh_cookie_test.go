package authhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestAuthHandler_RefreshCookies(t *testing.T) {
	h := NewAuthHandler(Deps{}, nil, nil).WithAppInfo("test-app", "test")

	w := httptest.NewRecorder()
	h.setRefreshCookieForRequest(w, httptest.NewRequest(http.MethodPost, "/auth/switch-company", nil), "refresh-token", time.Hour)
	cookies := w.Result().Cookies()
	if len(cookies) < 2 {
		t.Fatalf("cookies=%d", len(cookies))
	}

	w3 := httptest.NewRecorder()
	h.clearRefreshCookieForRequest(w3, httptest.NewRequest(http.MethodPost, "/auth/refresh-token", nil))
	for _, c := range w3.Result().Cookies() {
		if c.MaxAge >= 0 && c.Value != "" {
			t.Fatalf("cookie %s should be cleared", c.Name)
		}
	}
}

func TestAuthHandler_RefreshCookiesForRequest(t *testing.T) {
	h := NewAuthHandler(Deps{}, nil, nil).WithAppInfo("test-app", "development")
	req := httptest.NewRequest(http.MethodPost, "/auth/refresh-token", nil)
	req.Header.Set("X-Auth-Surface", "platform")

	w := httptest.NewRecorder()
	h.setRefreshCookieForRequest(w, req, "req-token", time.Hour)
	if len(w.Result().Cookies()) < 2 {
		t.Fatal("expected surface-specific refresh cookies")
	}

	w2 := httptest.NewRecorder()
	h.clearRefreshCookieForRequest(w2, req)
	for _, c := range w2.Result().Cookies() {
		if c.MaxAge >= 0 && c.Value != "" {
			t.Fatalf("cookie %s should be cleared", c.Name)
		}
	}
}

func TestAuthHandler_WithCORSOrigins(t *testing.T) {
	h := NewAuthHandler(Deps{}, nil, nil).WithCORSOrigins([]string{"https://app.example.com"})
	if len(h.corsOrigins) != 1 {
		t.Fatalf("origins=%v", h.corsOrigins)
	}
}

func TestHandleRedeemHandoffCode_RequiresTokenValidation(t *testing.T) {
	h := NewAuthHandler(Deps{}, nil, nil)
	req := httptest.NewRequest(http.MethodPost, "/auth/handoff/redeem", strings.NewReader(`{"handoff_code":"abc"}`))
	w := httptest.NewRecorder()
	h.HandleRedeemHandoffCode(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

type stubTenantOIDCLoader struct {
	cfg *plugincaps.TenantOIDCRuntimeConfig
	err error
}

func (s stubTenantOIDCLoader) LoadTenantOIDCForHost(_ context.Context, _ string) (*plugincaps.TenantOIDCRuntimeConfig, error) {
	return s.cfg, s.err
}

func TestTenantDomainAllowlist(t *testing.T) {
	h := NewAuthHandler(Deps{}, nil, nil).WithTenantOIDCLoader(stubTenantOIDCLoader{
		cfg: &plugincaps.TenantOIDCRuntimeConfig{DomainAllowlist: []string{"example.com"}},
	})
	list, err := h.tenantDomainAllowlist(context.Background(), "acme.example.com")
	if err != nil || len(list) != 1 || list[0] != "example.com" {
		t.Fatalf("list=%v err=%v", list, err)
	}
	if got, err := NewAuthHandler(Deps{}, nil, nil).tenantDomainAllowlist(context.Background(), "x"); err != nil || got != nil {
		t.Fatalf("expected nil without loader, got %v err=%v", got, err)
	}
	failing := NewAuthHandler(Deps{}, nil, nil).WithTenantOIDCLoader(stubTenantOIDCLoader{
		err: context.DeadlineExceeded,
	})
	if _, err := failing.tenantDomainAllowlist(context.Background(), "acme.example.com"); err == nil {
		t.Fatal("expected tenantDomainAllowlist to fail closed on loader error")
	}
}

func TestRefreshCookieOptions_SecureOnlyWhenProductionLike(t *testing.T) {
	cases := []struct {
		env    string
		secure bool
	}{
		{"development", false},
		{"test", false},
		{"staging", true},
		{"production", true},
	}
	for _, tc := range cases {
		h := NewAuthHandler(Deps{}, nil, nil).WithAppInfo("test-app", config.Env(tc.env))
		secure, _ := h.refreshCookieOptions()
		if secure != tc.secure {
			t.Fatalf("env %s: Secure=%v, want %v", tc.env, secure, tc.secure)
		}
	}
}

func TestAuthHandler_DeliverRefreshToken(t *testing.T) {
	h := NewAuthHandler(Deps{}, nil, nil).WithAppInfo("test-app", "production")

	browser := httptest.NewRequest(http.MethodPost, "/auth/refresh-token", nil)
	browser.Header.Set("Origin", "https://app.example.com")
	w := httptest.NewRecorder()
	var resp authtypes.LoginResponse
	h.deliverRefreshToken(w, browser, &resp, "browser-token", time.Hour)
	if resp.RefreshToken != "" {
		t.Fatal("a browser must never get the refresh token in the body")
	}
	if len(w.Result().Cookies()) < 2 {
		t.Fatal("a browser gets the refresh cookie")
	}

	native := httptest.NewRequest(http.MethodPost, "/auth/refresh-token", nil)
	native.Header.Set("X-Login-Channel", "mobile")
	w = httptest.NewRecorder()
	resp = authtypes.LoginResponse{}
	h.deliverRefreshToken(w, native, &resp, "native-token", time.Hour)
	if resp.RefreshToken != "native-token" {
		t.Fatalf("native app gets the token in the body; got %q", resp.RefreshToken)
	}
	if n := len(w.Result().Cookies()); n != 0 {
		t.Fatalf("native app must not get cookies; got %d", n)
	}
}
