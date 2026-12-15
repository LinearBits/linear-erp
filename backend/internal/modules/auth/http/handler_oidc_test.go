package authhttp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authhttp "github.com/LinearBits/linear-erp/internal/modules/auth/http"
	oidcclient "github.com/LinearBits/linear-erp/internal/platform/authcore/oidc"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type stubTenantOIDCLoader struct {
	cfg *plugincaps.TenantOIDCRuntimeConfig
	err error
}

func (s *stubTenantOIDCLoader) LoadTenantOIDCForHost(_ context.Context, _ string) (*plugincaps.TenantOIDCRuntimeConfig, error) {
	return s.cfg, s.err
}

func TestAuthHandler_HandleOIDCConfig_TenantLoaderErrorNoPlatformFallback(t *testing.T) {
	platformClient := oidcclient.NewClient(oidcclient.Config{
		Issuer:       "https://idp.example.com",
		ClientID:     "platform-app",
		ClientSecret: "platform-secret",
	})
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil).
		WithOIDCClient(platformClient).
		WithTenantOIDCLoader(&stubTenantOIDCLoader{err: errors.New("tenant oidc client secret unavailable")})

	req := httptest.NewRequest(
		http.MethodGet,
		"/auth/oidc/config?redirect_uri=http://localhost/login&tenant_workspace=acme.localhost",
		nil,
	)
	w := httptest.NewRecorder()
	h.HandleOIDCConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", w.Code, w.Body.String())
	}
	var wrap struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &wrap); err != nil {
		t.Fatal(err)
	}
	if wrap.Data["enabled"] != false {
		t.Fatalf("expected enabled=false when tenant SSO fails, got %v", wrap.Data["enabled"])
	}
}

var _ authhttp.TenantOIDCLoader = (*stubTenantOIDCLoader)(nil)

func TestAuthHandler_HandleOIDCConfig_Disabled(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/auth/oidc/config?redirect_uri=http://localhost/login", nil)
	w := httptest.NewRecorder()
	h.HandleOIDCConfig(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var wrap struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &wrap); err != nil {
		t.Fatal(err)
	}
	if wrap.Data["enabled"] != false {
		t.Fatalf("expected enabled=false, got %v", wrap.Data["enabled"])
	}
}

func TestAuthHandler_HandleOIDCConfig_MissingRedirectURI(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil).
		WithOIDCClient(oidcclient.NewClient(oidcclient.Config{
			Issuer:       "https://idp.example.com",
			ClientID:     "app",
			ClientSecret: "secret",
		}))
	req := httptest.NewRequest(http.MethodGet, "/auth/oidc/config", nil)
	w := httptest.NewRecorder()
	h.HandleOIDCConfig(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestAuthHandler_HandleOIDCCallback_NotConfigured(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	body := bytes.NewBufferString(`{"code":"c","state":"s"}`)
	req := httptest.NewRequest(http.MethodPost, "/auth/oidc/callback", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleOIDCCallback(w, req)

	if w.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestAuthHandler_HandleOIDCCallback_InvalidState(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil).
		WithOIDCClient(oidcclient.NewClient(oidcclient.Config{
			Issuer:       "https://idp.example.com",
			ClientID:     "app",
			ClientSecret: "secret",
		}))
	body := bytes.NewBufferString(`{"code":"auth-code","state":"unknown-state"}`)
	req := httptest.NewRequest(http.MethodPost, "/auth/oidc/callback", body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleOIDCCallback(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "oidc authentication failed") {
		t.Fatalf("expected oidc auth failure message, got %s", w.Body.String())
	}
}

func TestAuthHandler_HandleOIDCCallback_DecodeError(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil).
		WithOIDCClient(oidcclient.NewClient(oidcclient.Config{
			Issuer:       "https://idp.example.com",
			ClientID:     "app",
			ClientSecret: "secret",
		}))
	req := httptest.NewRequest(http.MethodPost, "/auth/oidc/callback", bytes.NewBufferString("not-json"))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleOIDCCallback(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}
