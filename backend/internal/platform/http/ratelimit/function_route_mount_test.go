package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

// The API mounts the function limiter with Use on the /functions router
// (platform/app routes.go), where chi has not resolved {fn} yet. The limit
// must still apply to the function named in the path.
func TestFunctionRateLimit_AppliesWhenMountedBeforeRouting(t *testing.T) {
	_, rdb := newMiniRedis(t)
	ConfigureTrustedProxyCount(0)
	root := chi.NewRouter()
	root.Route("/api/v1/functions", func(r chi.Router) {
		r.Use(FunctionRateLimitMiddleware(rdb, map[string]int{"requestPasswordReset": 2}))
		r.Post("/{fn}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	})
	call := func(fn string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/functions/"+fn, nil)
		req.RemoteAddr = "203.0.113.7:4000"
		rec := httptest.NewRecorder()
		root.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := range 2 {
		if code := call("requestPasswordReset"); code != http.StatusOK {
			t.Fatalf("call %d: %d", i+1, code)
		}
	}
	if code := call("requestPasswordReset"); code != http.StatusTooManyRequests {
		t.Fatalf("third call within the minute must be limited, got %d", code)
	}
	if code := call("requestPasswordReset%20"); code != http.StatusTooManyRequests {
		t.Fatalf("whitespace-padded call must still hit the target function limit, got %d", code)
	}
	if code := call("someOtherFunction"); code != http.StatusOK {
		t.Fatalf("a function without a limit is not limited, got %d", code)
	}
}

func TestFunctionNameFromPath(t *testing.T) {
	for path, want := range map[string]string{
		"/api/v1/functions/verifyEmployeePIN":   "verifyEmployeePIN",
		"/api/v1/functions/verifyEmployeePIN/":  "verifyEmployeePIN",
		"/api/v1/functions/verifyEmployeePIN ":  "verifyEmployeePIN",
		"/api/v1/functions/ verifyEmployeePIN":  "verifyEmployeePIN",
		"/functions/x":                          "x",
		"/api/v1/functions/":                    "",
		"/api/v1/functions/a/b":                 "",
		"/api/v1/entities/Product":              "",
	} {
		if got := functionNameFromPath(path); got != want {
			t.Errorf("functionNameFromPath(%q) = %q, want %q", path, got, want)
		}
	}
}
