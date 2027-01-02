package possessionhttp

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/config"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"

	postypes "github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
)

// deviceFingerprintHeader carries the terminal's device fingerprint on verify/
// rotation calls. The value is base64-encoded JSON of a DeviceFingerprint so the
// same signals collected at claim time can be re-validated against the bound
// device without a request body (these endpoints are also called with no body).
const deviceFingerprintHeader = "X-POS-Device-Fingerprint"

// readDeviceFingerprintFromRequest extracts an optional device fingerprint from
// the request header. Returns nil when absent or unparseable, leaving the
// fingerprint-required decision to the service layer.
func readDeviceFingerprintFromRequest(r *http.Request) *postypes.DeviceFingerprint {
	raw := strings.TrimSpace(r.Header.Get(deviceFingerprintHeader))
	if raw == "" {
		return nil
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil
	}
	var fp postypes.DeviceFingerprint
	if err := json.Unmarshal(decoded, &fp); err != nil {
		return nil
	}
	return &fp
}

// deviceIDFromToken reads the device id a device token names, without
// verifying the token: it only decides whose cookie an unbind clears.
func deviceIDFromToken(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		DeviceID string `json:"device_id"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return ""
	}
	return strings.TrimSpace(claims.DeviceID)
}

const (
	// deviceTokenCookieName is the cookie that carries the POS device JWT.
	// HttpOnly + Secure + SameSite=Strict so JavaScript cannot read it.
	//nolint:gosec // G101: cookie name constant, not credentials.
	deviceTokenCookieName = "lb_pos_device"
)

// setDeviceTokenCookie writes the device JWT into an HttpOnly cookie.
func setDeviceTokenCookie(w http.ResponseWriter, token string, ttl time.Duration) {
	//nolint:gosec // G124: Secure follows isSecureEnv(); HttpOnly and SameSiteStrict are enabled.
	http.SetCookie(w, &http.Cookie{
		Name:     deviceTokenCookieName,
		Value:    token,
		Path:     "/api",
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		Secure:   isSecureEnv(),
		SameSite: http.SameSiteStrictMode,
	})
}

// clearDeviceTokenCookie expires the device token cookie.
func clearDeviceTokenCookie(w http.ResponseWriter) {
	//nolint:gosec // G124: clearing cookie; Secure follows isSecureEnv().
	http.SetCookie(w, &http.Cookie{
		Name:     deviceTokenCookieName,
		Value:    "",
		Path:     "/api",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isSecureEnv(),
		SameSite: http.SameSiteStrictMode,
	})
}

// readDeviceTokenFromRequest returns the device JWT from the device cookie.
func readDeviceTokenFromRequest(r *http.Request) string {
	if cookie, err := r.Cookie(deviceTokenCookieName); err == nil {
		return cookie.Value
	}
	return ""
}

// isSecureEnv reports whether cookies need the Secure flag: everywhere but a
// developer's machine, which serves plain HTTP.
func isSecureEnv() bool {
	return !config.ProcessEnv().IsDevelopment()
}

// clientIP returns the client IP using the platform's resolver, which trusts
// X-Forwarded-For / proxy headers only when RemoteAddr is itself a trusted
// (private/loopback) proxy, so callers cannot spoof their way past the tenant
// CIDR allowlist and the per-IP claim/login rate limits.
func clientIP(r *http.Request) string {
	if resolved := audit.IPFromContext(r.Context()); resolved != "" {
		return resolved
	}
	if count := platformhttp.TrustedProxyCount(); count > 0 {
		return platformhttp.ClientIPWithTrustedProxies(r, count)
	}
	return platformhttp.ClientIP(r)
}
