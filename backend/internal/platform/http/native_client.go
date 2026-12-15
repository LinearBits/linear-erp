package http

import (
	"net/http"
	"strings"
)

// NativeClientHeader is the header the first-party ERP Escape mobile app sends
// on every request ("X-Login-Channel: mobile"); the login handler already reads
// the same header to pick the session channel.
const NativeClientHeader = "X-Login-Channel"

// NativeClientChannel is the NativeClientHeader value the mobile app sends.
const NativeClientChannel = "mobile"

// IsNativeClientRequest reports a request from the native app: it declares the
// mobile channel and carries neither Origin nor Referer. Browsers attach an
// Origin to every POST and cannot send a custom header cross-site without a
// CORS preflight, so a browser can never satisfy both conditions.
//
// Native requests hold no ambient credential: the app keeps its refresh token
// in the device keychain and sends it in the request body, and it never gets a
// refresh cookie (see authhttp deliverRefreshToken).
func IsNativeClientRequest(r *http.Request) bool {
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get(NativeClientHeader)), NativeClientChannel) {
		return false
	}
	return r.Header.Get("Origin") == "" && r.Header.Get("Referer") == ""
}
