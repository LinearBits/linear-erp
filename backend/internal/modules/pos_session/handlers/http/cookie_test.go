package possessionhttp

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	postypes "github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func TestReadDeviceFingerprintFromRequest(t *testing.T) {
	fp := postypes.DeviceFingerprint{UserAgent: "pos-terminal", Platform: "linux"}
	raw, _ := json.Marshal(fp)
	encoded := base64.StdEncoding.EncodeToString(raw)

	req := httptest.NewRequest(http.MethodPost, "/verify", nil)
	req.Header.Set(deviceFingerprintHeader, encoded)
	got := readDeviceFingerprintFromRequest(req)
	if got == nil || got.UserAgent != "pos-terminal" {
		t.Fatalf("got %+v", got)
	}

	req.Header.Set(deviceFingerprintHeader, "not-base64")
	if readDeviceFingerprintFromRequest(req) != nil {
		t.Fatal("expected nil for invalid encoding")
	}
}

func TestDeviceTokenCookieRoundTrip(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	rec := httptest.NewRecorder()
	setDeviceTokenCookie(rec, "device-jwt", time.Hour)
	req := httptest.NewRequest(http.MethodGet, "/api/pos/verify", nil)
	for _, c := range rec.Result().Cookies() {
		req.AddCookie(c)
	}
	if got := readDeviceTokenFromRequest(req); got != "device-jwt" {
		t.Fatalf("cookie read=%q", got)
	}
}

// The device token is read from its HttpOnly cookie only.
func TestReadDeviceTokenFromRequest_IgnoresAuthorizationHeader(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/pos/verify", nil)
	req.Header.Set("Authorization", "Bearer header-jwt")
	if got := readDeviceTokenFromRequest(req); got != "" {
		t.Fatalf("got %q, want no token", got)
	}
}

func TestClearDeviceTokenCookie(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	rec := httptest.NewRecorder()
	clearDeviceTokenCookie(rec)
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].MaxAge != -1 || cookies[0].Value != "" {
		t.Fatalf("cookies=%+v", cookies)
	}
}

func TestIsSecureEnv(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	if !isSecureEnv() {
		t.Fatal("expected secure in production")
	}
	t.Setenv("APP_ENV", "test")
	if !isSecureEnv() {
		t.Fatal("expected secure in test")
	}
	t.Setenv("APP_ENV", "development")
	if isSecureEnv() {
		t.Fatal("expected insecure in development")
	}
}

// The device cookie lives as long as the device token it carries: a tenant
// device lifetime longer than the server default must not lose the cookie
// (and the pairing) at the default.
func TestDeviceCookieTTL_FollowsTheDeviceToken(t *testing.T) {
	h := NewRoutes(&publicRoutesStub{}, testAuthPort{}) // server default: one hour
	got := h.deviceCookieTTL(time.Now().Add(90 * 24 * time.Hour).Unix())
	if got < 89*24*time.Hour || got > 90*24*time.Hour {
		t.Fatalf("cookie ttl = %v, want the token's 90 days", got)
	}
	for _, expiresAt := range []int64{0, time.Now().Add(-time.Minute).Unix()} {
		if got := h.deviceCookieTTL(expiresAt); got != time.Hour {
			t.Fatalf("cookie ttl for expiry %d = %v, want the server default", expiresAt, got)
		}
	}
}

func TestClientIP_PrefersAuditContextAndTrustedProxyCount(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/claim", nil)
	req.RemoteAddr = "10.0.0.5:1234"
	req.Header.Set("X-Forwarded-For", "198.51.100.7, 203.0.113.9")

	t.Cleanup(func() { platformhttp.ConfigureAllowlistTrustedProxyCount(0) })
	platformhttp.ConfigureAllowlistTrustedProxyCount(1)
	if got := clientIP(req); got != "198.51.100.7" {
		t.Fatalf("clientIP with TrustedProxyCount(1) = %q, want 198.51.100.7", got)
	}

	reqCtx := req.WithContext(audit.WithIPAddress(req.Context(), "192.0.2.44"))
	if got := clientIP(reqCtx); got != "192.0.2.44" {
		t.Fatalf("clientIP with audit context = %q, want 192.0.2.44", got)
	}
}
