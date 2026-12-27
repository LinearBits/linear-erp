package authhttp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authhttp "github.com/LinearBits/linear-erp/internal/modules/auth/http"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func reqWithAuthUser(r *http.Request, userID string) *http.Request {
	claims := &platformauth.Claims{UserID: userID, Role: "tenant_admin"}
	ctx := context.WithValue(r.Context(), platformauth.ClaimsContextKey, claims)
	return r.WithContext(ctx)
}

func TestAuthHandler_HandleMFAStatus_Unauthenticated(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/auth/mfa/status", nil)
	w := httptest.NewRecorder()
	h.HandleMFAStatus(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestAuthHandler_HandleMFAStatus_OK(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	req := reqWithAuthUser(httptest.NewRequest(http.MethodGet, "/auth/mfa/status", nil), "u1")
	w := httptest.NewRecorder()
	h.HandleMFAStatus(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestAuthHandler_HandleMFASetup_OK(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	req := reqWithAuthUser(httptest.NewRequest(http.MethodPost, "/auth/mfa/setup", nil), "u1")
	w := httptest.NewRecorder()
	h.HandleMFASetup(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestAuthHandler_HandleMFAConfirm_Validation(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	body := bytes.NewBufferString(`{"code":"123"}`)
	req := reqWithAuthUser(httptest.NewRequest(http.MethodPost, "/auth/mfa/confirm", body), "u1")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleMFAConfirm(w, req)
	if w.Code == http.StatusOK {
		t.Fatal("expected validation error for short OTP")
	}
	if got := w.Body.String(); !strings.Contains(got, `"message":"code must be a 6-digit numeric code"`) {
		t.Fatalf("the person reads %s", got)
	}
}

func TestAuthHandler_HandleMFAConfirm_OK(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	body, _ := json.Marshal(map[string]string{"code": "123456"})
	req := reqWithAuthUser(httptest.NewRequest(http.MethodPost, "/auth/mfa/confirm", bytes.NewReader(body)), "u1")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleMFAConfirm(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestAuthHandler_HandleMFADisable_OK(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	body, _ := json.Marshal(map[string]string{"code": "654321"})
	req := reqWithAuthUser(httptest.NewRequest(http.MethodPost, "/auth/mfa/disable", bytes.NewReader(body)), "u1")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleMFADisable(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestAuthHandler_HandleSessionPolicy(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	req := reqWithAuthUser(httptest.NewRequest(http.MethodGet, "/auth/session-policy", nil), "u1")
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{Role: "manager"}))
	w := httptest.NewRecorder()
	h.HandleSessionPolicy(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestAuthHandler_HandleSwitchCompany(t *testing.T) {
	svc := newStubAuthService()
	h := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	body, _ := json.Marshal(map[string]string{"company_id": "c1"})
	req := reqWithAuthUser(httptest.NewRequest(http.MethodPost, "/auth/switch-company", bytes.NewReader(body)), "u1")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleSwitchCompany(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if svc.lastSwitchCompany != "c1" {
		t.Fatalf("SwitchCompany got %q, want c1", svc.lastSwitchCompany)
	}
}

func TestAuthHandler_HandleSwitchCompany_MissingCompany(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	req := reqWithAuthUser(httptest.NewRequest(http.MethodPost, "/auth/switch-company", bytes.NewReader([]byte(`{}`))), "u1")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.HandleSwitchCompany(w, req)
	if w.Code == http.StatusOK {
		t.Fatal("expected error when company_id missing")
	}
}
