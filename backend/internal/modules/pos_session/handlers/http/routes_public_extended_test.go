package possessionhttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	postypes "github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
)

type publicRoutesStub struct {
	postypes.Service
	cashierLoginCalled bool
	loginDeviceToken   string
	verifyCalled       bool
}

func (s *publicRoutesStub) CashierLogin(_ context.Context, req postypes.CashierLoginRequest, _ string) (*postypes.CashierLoginResponse, error) {
	s.cashierLoginCalled = true
	s.loginDeviceToken = req.DeviceToken
	return &postypes.CashierLoginResponse{DeviceToken: "rotated-token", SessionToken: "sess"}, nil
}

func (s *publicRoutesStub) CashierLogout(context.Context, postypes.CashierLogoutRequest) error {
	return nil
}

func (s *publicRoutesStub) GenerateDeviceLink(_ context.Context, _ string, _ postypes.DeviceLinkGenerateRequest) (*postypes.DeviceLinkGenerateResponse, error) {
	return &postypes.DeviceLinkGenerateResponse{PairingToken: "link-tok"}, nil
}

func (s *publicRoutesStub) ClaimDeviceLink(_ context.Context, _ postypes.DeviceLinkClaimRequest, _ string) (*postypes.DeviceLinkClaimResponse, error) {
	return &postypes.DeviceLinkClaimResponse{DeviceToken: "device-tok"}, nil
}

func (s *publicRoutesStub) RevokeDeviceLink(_ context.Context, _ string, _ postypes.DeviceLinkRevokeRequest) error {
	return nil
}

func (s *publicRoutesStub) GetDeviceLinkStatus(_ context.Context, _, _ string) (*postypes.DeviceLinkStatusResponse, error) {
	return &postypes.DeviceLinkStatusResponse{Status: postypes.DeviceLinkStatusPending}, nil
}

func (s *publicRoutesStub) VerifyDevice(_ context.Context, _ string, _ string, _ *postypes.DeviceFingerprint) (*postypes.VerifyDeviceResponse, error) {
	s.verifyCalled = true
	return &postypes.VerifyDeviceResponse{
		DeviceID: "dev-1", DeviceToken: "fresh-token",
		TenantID: "t1", CompanyID: "c1", Status: "active",
	}, nil
}

func (s *publicRoutesStub) CashierBundle(_ context.Context, _ string, _ string, _ *postypes.DeviceFingerprint) (*postypes.CashierBundleResponse, error) {
	return &postypes.CashierBundleResponse{}, nil
}

func (s *publicRoutesStub) UpdateTenantSecurity(_ context.Context, _, _ string, _ postypes.TenantSecurityRequest) (*postypes.TenantSecurityResponse, error) {
	return &postypes.TenantSecurityResponse{}, nil
}

func (s *publicRoutesStub) DeviceTTL() time.Duration { return time.Hour }

// The device token comes from the device cookie; a rotated one is set back
// as the cookie and never appears in the body.
func TestHandleCashierLogin(t *testing.T) {
	svc := &publicRoutesStub{}
	h := NewRoutes(svc, testAuthPort{})
	body := strings.NewReader(`{"user_id":"u1","pin":"1234"}`)
	r := httptest.NewRequest(http.MethodPost, "/pos/sessions/cashier-login", body)
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: deviceTokenCookieName, Value: "cookie-tok"})
	w := httptest.NewRecorder()
	h.handleCashierLogin(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if !svc.cashierLoginCalled || svc.loginDeviceToken != "cookie-tok" {
		t.Fatalf("CashierLogin called=%v with device token %q, want the cookie's", svc.cashierLoginCalled, svc.loginDeviceToken)
	}
	if strings.Contains(w.Body.String(), "rotated-token") {
		t.Fatalf("device token leaked into the body: %s", w.Body.String())
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != deviceTokenCookieName || cookies[0].Value != "rotated-token" {
		t.Fatalf("cookies=%+v, want the rotated device cookie", cookies)
	}
}

// A body device_token is not a field of the request.
func TestHandleCashierLogin_RejectsBodyDeviceToken(t *testing.T) {
	h := NewRoutes(&publicRoutesStub{}, testAuthPort{})
	r := httptest.NewRequest(http.MethodPost, "/pos/sessions/cashier-login", strings.NewReader(`{"pin":"1234","device_token":"dev-tok"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.handleCashierLogin(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", w.Code, w.Body.String())
	}
}

// A cashier logout ends the cashier session only: the terminal keeps its
// device cookie, so the next cashier can log in without re-pairing.
func TestHandleCashierLogout_KeepsDeviceCookie(t *testing.T) {
	h := NewRoutes(&publicRoutesStub{}, testAuthPort{})
	r := httptest.NewRequest(http.MethodPost, "/pos/sessions/cashier-logout", strings.NewReader(`{"session_token":"sess"}`))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: deviceTokenCookieName, Value: "cookie-tok"})
	w := httptest.NewRecorder()
	h.handleCashierLogout(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if cookies := w.Result().Cookies(); len(cookies) != 0 {
		t.Fatalf("logout touched cookies: %+v", cookies)
	}
}

func TestHandleGenerateDeviceLink(t *testing.T) {
	h := NewRoutes(&publicRoutesStub{}, testAuthPort{})
	body := strings.NewReader(`{"register_id":"reg-1","method":"numeric"}`)
	r := httptest.NewRequest(http.MethodPost, "/auth/device-link/generate", body)
	r.Header.Set("Content-Type", "application/json")
	r = withScopeAndPerm(r, "tenant-A")
	w := httptest.NewRecorder()
	h.handleGenerateDeviceLink(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestHandleClaimDeviceLink(t *testing.T) {
	h := NewRoutes(&publicRoutesStub{}, testAuthPort{})
	router := chi.NewRouter()
	router.Route("/api/v1/public", h.MountPublic)
	body := strings.NewReader(`{"pairing_token":"pair-tok"}`)
	r := httptest.NewRequest(http.MethodPost, "/api/v1/public/auth/device-link/claim", body)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != deviceTokenCookieName || !cookies[0].HttpOnly {
		t.Fatal("pairing must set an HttpOnly device cookie")
	}
	if strings.Contains(w.Body.String(), "device-tok") {
		t.Fatal("pairing exposed the device token in the response body")
	}
}

func TestHandleVerifyDevice(t *testing.T) {
	svc := &publicRoutesStub{}
	h := NewRoutes(svc, testAuthPort{})
	r := httptest.NewRequest(http.MethodPost, "/pos/device/verify", nil)
	r.AddCookie(&http.Cookie{Name: deviceTokenCookieName, Value: "jwt-token"})
	w := httptest.NewRecorder()
	h.handleVerifyDevice(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if !svc.verifyCalled {
		t.Fatal("expected VerifyDevice delegation")
	}
}

func TestHandleDeviceMe(t *testing.T) {
	h := NewRoutes(&publicRoutesStub{}, testAuthPort{})
	r := httptest.NewRequest(http.MethodGet, "/pos/device/me", nil)
	r.AddCookie(&http.Cookie{Name: deviceTokenCookieName, Value: "jwt-token"})
	w := httptest.NewRecorder()
	h.handleDeviceMe(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestHandleCashierBundle(t *testing.T) {
	h := NewRoutes(&publicRoutesStub{}, testAuthPort{})
	r := httptest.NewRequest(http.MethodPost, "/pos/device/cashier-bundle", nil)
	r.AddCookie(&http.Cookie{Name: deviceTokenCookieName, Value: "jwt-token"})
	w := httptest.NewRecorder()
	h.handleCashierBundle(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestHandleUpdateTenantSecurity(t *testing.T) {
	h := NewRoutes(&publicRoutesStub{}, testAuthPort{})
	body := strings.NewReader(`{"pin_lockout_threshold":5}`)
	r := httptest.NewRequest(http.MethodPut, "/pos/tenant-security", body)
	r.Header.Set("Content-Type", "application/json")
	r = withScopeAndPerm(r, "tenant-A")
	w := httptest.NewRecorder()
	h.handleUpdateTenantSecurity(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestHandleRevokeDeviceLink(t *testing.T) {
	h := NewRoutes(&publicRoutesStub{}, testAuthPort{})
	body := strings.NewReader(`{"token":"link-tok"}`)
	r := httptest.NewRequest(http.MethodPost, "/auth/device-link/revoke", body)
	r.Header.Set("Content-Type", "application/json")
	r = withScopeAndPerm(r, "tenant-A")
	w := httptest.NewRecorder()
	h.handleRevokeDeviceLink(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestHandleDeviceLinkStatus(t *testing.T) {
	h := NewRoutes(&publicRoutesStub{}, testAuthPort{})
	r := httptest.NewRequest(http.MethodGet, "/auth/device-link/status?token=link-tok", nil)
	r = withScopeAndPerm(r, "tenant-A")
	w := httptest.NewRecorder()
	h.handleDeviceLinkStatus(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}
