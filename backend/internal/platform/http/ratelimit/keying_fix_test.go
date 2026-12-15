package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func newMiniRedis(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		_ = rdb.Close()
		mr.Close()
	})
	return mr, rdb
}

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
}

// A public function has no signed-in caller. Its limit was one bucket per
// tenant, so one client that used it up locked the function (password reset,
// signup) for every other visitor of that tenant.
func TestFunctionRateLimit_AnonymousCallersAreLimitedPerClientIP(t *testing.T) {
	_, rdb := newMiniRedis(t)
	h := FunctionRateLimitMiddleware(rdb, map[string]int{"requestPasswordReset": 2})(okHandler())
	call := func(remoteAddr string, scope tenant.Scope) int {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/functions/requestPasswordReset", nil)
		req.RemoteAddr = remoteAddr
		req = req.WithContext(tenant.WithScope(req.Context(), scope))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	anonymous := tenant.Scope{TenantID: "tenant-1"}
	for i := range 2 {
		if code := call("203.0.113.5:4000", anonymous); code != http.StatusOK {
			t.Fatalf("request %d from the first client: %d", i+1, code)
		}
	}
	if code := call("203.0.113.5:4001", anonymous); code != http.StatusTooManyRequests {
		t.Fatalf("the first client is over its limit, got %d", code)
	}
	if code := call("198.51.100.9:4000", anonymous); code != http.StatusOK {
		t.Fatalf("another visitor was locked out by the first client's requests: %d", code)
	}

	// Signed-in callers keep one budget per tenant (e.g. a paid AI function).
	signedIn := func(user string) tenant.Scope { return tenant.Scope{TenantID: "tenant-2", UserID: user} }
	for _, user := range []string{"u1", "u2"} {
		if code := call("203.0.113.5:4000", signedIn(user)); code != http.StatusOK {
			t.Fatalf("signed-in request by %s: %d", user, code)
		}
	}
	if code := call("198.51.100.9:4000", signedIn("u3")); code != http.StatusTooManyRequests {
		t.Fatalf("the tenant budget of signed-in callers is shared, got %d", code)
	}
}

// RATE_LIMIT_TENANT_<ID>_RPM was honoured only by the in-memory limiter, which
// production (Redis) does not use.
func TestTenantRateLimitMiddleware_RedisHonoursPerTenantOverride(t *testing.T) {
	_, rdb := newMiniRedis(t)
	t.Setenv("RATE_LIMIT_TENANT_BIG_TENANT_RPM", "3")
	h := TenantRateLimitMiddleware(rdb, 1)(okHandler())
	call := func(tenantID string) int {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Product", nil)
		req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: tenantID}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := range 3 {
		if code := call("big-tenant"); code != http.StatusOK {
			t.Fatalf("request %d of a tenant with a limit of 3: %d", i+1, code)
		}
	}
	if code := call("big-tenant"); code != http.StatusTooManyRequests {
		t.Fatalf("fourth request must be limited, got %d", code)
	}
	if code := call("other"); code != http.StatusOK {
		t.Fatalf("first request of a default tenant: %d", code)
	}
	if code := call("other"); code != http.StatusTooManyRequests {
		t.Fatalf("a tenant without an override keeps the default limit, got %d", code)
	}
}

// The window starts at the first request. Renewing the expiry on every request
// kept one counter alive for as long as requests kept coming, so steady use
// below the limit ended in a permanent 429.
func TestPluginRateLimitMiddleware_WindowIsNotExtendedByLaterRequests(t *testing.T) {
	mr, rdb := newMiniRedis(t)
	h := PluginRateLimitMiddleware(rdb, 2, time.Minute, func(*http.Request) string { return "workflow" })(okHandler())
	call := func() int {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "tenant-a"}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := call(); code != http.StatusOK {
		t.Fatalf("first request: %d", code)
	}
	mr.FastForward(40 * time.Second)
	if code := call(); code != http.StatusOK {
		t.Fatalf("second request, same window: %d", code)
	}
	mr.FastForward(30 * time.Second) // 70s after the first request
	if code := call(); code != http.StatusOK {
		t.Fatalf("a request in the next window was counted against the previous one: %d", code)
	}
}
