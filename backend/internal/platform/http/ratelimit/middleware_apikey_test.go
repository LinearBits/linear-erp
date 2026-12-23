package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Each API key has its own budget; a signed-in user is not counted.
func TestAPIKeyRateLimitMiddleware(t *testing.T) {
	h := APIKeyRateLimitMiddleware(nil, 2)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	call := func(user string) int {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/products", nil)
		req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1", UserID: user}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := 0; i < 2; i++ {
		if code := call("apikey:key-a"); code != http.StatusOK {
			t.Fatalf("request %d of key a: %d", i+1, code)
		}
	}
	if code := call("apikey:key-a"); code != http.StatusTooManyRequests {
		t.Fatalf("third request of key a: %d, want 429", code)
	}
	if code := call("apikey:key-b"); code != http.StatusOK {
		t.Fatalf("key b shares key a's budget: %d", code)
	}
	for i := 0; i < 5; i++ {
		if code := call("user-1"); code != http.StatusOK {
			t.Fatalf("signed-in user limited by the API key budget: %d", code)
		}
	}
}

func TestAPIKeyBudget(t *testing.T) {
	cases := []struct{ server, own, want int }{
		{300, 0, 300}, {300, 60, 60}, {60, 300, 60}, {0, 60, 60}, {-1, 60, 60}, {0, 0, 0},
	}
	for _, tc := range cases {
		if got := apiKeyBudget(tc.server, tc.own); got != tc.want {
			t.Errorf("server %d, own %d: %d, want %d", tc.server, tc.own, got, tc.want)
		}
	}
}
