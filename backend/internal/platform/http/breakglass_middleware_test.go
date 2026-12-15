package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/audit/breakglass"
)

func TestBreakGlassMiddlewareRequiresAReason(t *testing.T) {
	var active bool
	var reason string
	handler := BreakGlassMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		active, reason = breakglass.Active(r.Context()), breakglass.Reason(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))
	cases := []struct {
		name       string
		reason     string
		wantStatus int
		wantActive bool
	}{
		{"no reason", "", http.StatusBadRequest, false},
		{"blank reason", "   ", http.StatusBadRequest, false},
		{"reason too long", strings.Repeat("x", breakglass.MaxReasonLength+1), http.StatusBadRequest, false},
		{"reason given", "incident 42: customer cannot see invoices", http.StatusNoContent, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			active, reason = false, ""
			req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Customer", nil)
			req.Header.Set(breakglass.HeaderBreakGlass, "1")
			if tc.reason != "" {
				req.Header.Set(breakglass.HeaderBreakGlassReason, tc.reason)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus || active != tc.wantActive {
				t.Fatalf("status=%d active=%v, want %d %v", rec.Code, active, tc.wantStatus, tc.wantActive)
			}
			if tc.wantActive && reason != tc.reason {
				t.Fatalf("reason = %q", reason)
			}
		})
	}

	// No override asked for: the request passes untouched.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/entities/Customer", nil))
	if rec.Code != http.StatusNoContent || active {
		t.Fatalf("plain request: status=%d active=%v", rec.Code, active)
	}
}
