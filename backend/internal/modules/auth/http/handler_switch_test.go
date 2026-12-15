package authhttp_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	authhttp "github.com/LinearBits/linear-erp/internal/modules/auth/http"
)

// A company or role switch continues the session with a new refresh token. A
// browser gets it only as the HttpOnly cookie (SEC-018): in the body, script on
// the page could read it. The native app gets it in the body and no cookie.
func TestSwitchHandlers_RefreshTokenDelivery(t *testing.T) {
	cases := []struct {
		name    string
		path    string
		body    map[string]string
		handle  func(h *authhttp.AuthHandler) http.HandlerFunc
		refresh string
	}{
		{
			name:    "switch company",
			path:    "/auth/switch-company",
			body:    map[string]string{"company_id": "c1"},
			handle:  func(h *authhttp.AuthHandler) http.HandlerFunc { return h.HandleSwitchCompany },
			refresh: "switched-refresh",
		},
		{
			name:    "switch role",
			path:    "/auth/switch-role",
			body:    map[string]string{"role_type": "manager"},
			handle:  func(h *authhttp.AuthHandler) http.HandlerFunc { return h.HandleSwitchActiveRole },
			refresh: "switched-role-refresh",
		},
	}
	for _, tc := range cases {
		for _, native := range []bool{false, true} {
			h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
			raw, _ := json.Marshal(tc.body)
			req := reqWithAuthUser(httptest.NewRequest(http.MethodPost, tc.path, bytes.NewReader(raw)), "u1")
			req.Header.Set("Content-Type", "application/json")
			if native {
				req.Header.Set("X-Login-Channel", "mobile")
			}
			w := httptest.NewRecorder()
			tc.handle(h)(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("%s native=%v: status=%d body=%s", tc.name, native, w.Code, w.Body.String())
			}
			var envelope struct {
				Data map[string]any `json:"data"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
				t.Fatalf("%s: decode: %v", tc.name, err)
			}
			resp := envelope.Data
			cookie := ""
			for _, c := range w.Result().Cookies() {
				if c.Name == authhttp.RefreshCookieName {
					cookie = c.Value
				}
			}
			bodyToken, _ := resp["refresh_token"].(string)
			if native {
				if bodyToken != tc.refresh || cookie != "" {
					t.Fatalf("%s native: body=%q cookie=%q, want body token and no cookie", tc.name, bodyToken, cookie)
				}
				continue
			}
			if bodyToken != "" {
				t.Fatalf("%s browser: refresh token leaked in the body: %q", tc.name, bodyToken)
			}
			if cookie != tc.refresh {
				t.Fatalf("%s browser: refresh cookie=%q, want %q", tc.name, cookie, tc.refresh)
			}
		}
	}
}
