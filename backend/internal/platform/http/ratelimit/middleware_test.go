package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestRateLimitMiddleware_ReturnsHandler(t *testing.T) {
	mw := RateLimitMiddleware(60)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := mw(next)
	if h == nil {
		t.Fatal("middleware should return non-nil handler")
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}

func TestLoginRateLimitMiddleware_RejectsSecondRequest(t *testing.T) {
	mw := LoginRateLimitMiddleware(nil, 1)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := mw(next)
	addr := "192.0.2.1:1234"
	do := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if do().Code != http.StatusOK {
		t.Fatal("first request should pass")
	}
	if code := do().Code; code != http.StatusTooManyRequests {
		t.Fatalf("second request should be 429, got %d", code)
	}
}

func TestRateLimitMiddleware_RejectsOverLimit(t *testing.T) {
	mw := RateLimitMiddleware(2)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := mw(next)
	addr := "192.0.2.2:1234"
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i, rec.Code)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = addr
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("third request: expected 429, got %d", rec.Code)
	}
}

func TestTenantRateLimiter_Middleware_RejectsOverLimit(t *testing.T) {
	rl := NewTenantRateLimiter(1)
	h := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t-rl"}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("first: expected 200, got %d", rec.Code)
	}
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("second: expected 429, got %d", rec2.Code)
	}
}

func TestDistributedRateLimitMiddleware_RedisNil_UseFallback(t *testing.T) {
	mw := DistributedRateLimitMiddleware(nil, 60, time.Minute)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := mw(next)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	// With nil Redis we use in-memory fallback; first request should pass
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 with nil Redis fallback, got %d", rec.Code)
	}
}

func TestTenantRateLimitMiddleware_RedisNil_UseFallback(t *testing.T) {
	mw := TenantRateLimitMiddleware(nil, 60)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := mw(next)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1"}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200 with nil Redis fallback, got %d", rec.Code)
	}
}

func TestFallbackLimit_StricterFractionWithFloor(t *testing.T) {
	// 10% of the configured limit, never below 1.
	if got := fallbackLimit(100); got != 10 {
		t.Errorf("fallbackLimit(100) = %d, want 10", got)
	}
	if got := fallbackLimit(5); got != 1 {
		t.Errorf("fallbackLimit(5) = %d, want 1 (floor)", got)
	}
	if got := fallbackLimit(0); got != 1 {
		t.Errorf("fallbackLimit(0) = %d, want 1 (floor)", got)
	}
}

func TestIsAuthSensitivePath(t *testing.T) {
	sensitive := []string{"/auth/login", "/api/v1/auth/token", "/users/password/reset", "/mfa/verify", "/otp"}
	for _, p := range sensitive {
		if !isAuthSensitivePath(p) {
			t.Errorf("isAuthSensitivePath(%q) = false, want true", p)
		}
	}
	notSensitive := []string{"/api/v1/orders", "/products", "/health"}
	for _, p := range notSensitive {
		if isAuthSensitivePath(p) {
			t.Errorf("isAuthSensitivePath(%q) = true, want false", p)
		}
	}
}

func TestTenantRateLimitMiddleware_NoTenant_PassesThrough(t *testing.T) {
	// With nil Redis, middleware uses in-memory fallback; with empty tenant it passes through
	mw := TenantRateLimitMiddleware(nil, 60)
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})
	h := mw(next)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	// No tenant in context
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !called {
		t.Error("handler should be called when tenant is empty")
	}
	if rec.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rec.Code)
	}
}

func TestDistributedRateLimitMiddleware_AuthPathFailsClosedWhenRedisUnavailable(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		DialTimeout:  20 * time.Millisecond,
		ReadTimeout:  20 * time.Millisecond,
		WriteTimeout: 20 * time.Millisecond,
	})
	defer rdb.Close()

	mw := DistributedRateLimitMiddleware(rdb, 60, time.Minute)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler must not run when auth path rate limit store is unavailable")
	})
	h := mw(next)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/public/auth/login", nil)
	req.RemoteAddr = "192.0.2.10:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 fail-closed on auth path, got %d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") != "5" {
		t.Fatalf("expected Retry-After=5, got %q", rec.Header().Get("Retry-After"))
	}
}

func TestTenantRateLimitMiddleware_AuthPathFailsClosedWhenRedisUnavailable(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		DialTimeout:  20 * time.Millisecond,
		ReadTimeout:  20 * time.Millisecond,
		WriteTimeout: 20 * time.Millisecond,
	})
	defer rdb.Close()

	mw := TenantRateLimitMiddleware(rdb, 60)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("handler must not run when auth path rate limit store is unavailable")
	})
	h := mw(next)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.RemoteAddr = "192.0.2.10:1234"
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1"}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 fail-closed on auth path, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRateLimitDecisionHelpers(t *testing.T) {
	ConfigureTrustedProxyCount(-1)
	ConfigureRateLimitRejectLogSampling(0)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/functions/expensive", nil)
	req.RemoteAddr = "198.51.100.2:1234"
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "tenant-1"}))

	global := deriveGlobalIPTarget(req, "global", 10)
	if global.policy != "global" || global.limit != 10 || global.key == "" {
		t.Fatalf("bad global target: %+v", global)
	}
	if empty := deriveEmptyTenantTarget(req, 3); empty.policy != "tenant_empty" || empty.metricScope != "tenant_empty" {
		t.Fatalf("bad empty tenant target: %+v", empty)
	}
	if tenantTarget := deriveTenantTarget("tenant-1", 20); tenantTarget.key != "rl:tenant:tenant-1" || tenantTarget.tenantID != "tenant-1" {
		t.Fatalf("bad tenant target: %+v", tenantTarget)
	}
	fnTarget, ok := resolveFunctionTarget(req, map[string]int{"expensive": 2}, "function")
	if !ok || fnTarget.function != "expensive" || fnTarget.tenantID != "tenant-1" {
		t.Fatalf("bad function target: %+v ok=%v", fnTarget, ok)
	}
	if _, ok := resolveFunctionTarget(req, map[string]int{"other": 2}, "function"); ok {
		t.Fatal("unexpected target for unconfigured function")
	}

	d := newRedisRateLimitDecision(fnTarget, redisRateCheckResult{Allowed: false, Current: 5, RetryAfter: 9}).
		withStandardHeaders(0, 12345).
		withRejection("too many expensive calls", map[string]any{"function": "expensive"})
	rec := httptest.NewRecorder()
	emitRateLimitHeaders(rec, d)
	if rec.Header().Get("X-RateLimit-Limit") != "2" || rec.Header().Get("Retry-After") != "9" {
		t.Fatalf("headers not emitted: %#v", rec.Header())
	}
	if got := rateLimitResetAt(0); got != 0 {
		t.Fatalf("rateLimitResetAt(0)=%d", got)
	}
}

func TestStatusSniffResponseWriter(t *testing.T) {
	rec := httptest.NewRecorder()
	sn := &statusSniffResponseWriter{ResponseWriter: rec}
	if _, err := sn.Write([]byte("ok")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if sn.code != http.StatusOK || !sn.wroteHeader {
		t.Fatalf("write should sniff 200, got code=%d wrote=%v", sn.code, sn.wroteHeader)
	}
	sn.WriteHeader(http.StatusCreated)
	if sn.code != http.StatusOK {
		t.Fatalf("second WriteHeader should not change sniffed code, got %d", sn.code)
	}
	sn.Flush()
}

func TestRejectRateLimitedRequestWritesProblemResponse(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/limited", nil)
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "tenant-1"}))
	target := deriveTenantTarget("tenant-1", 1)
	decision := newFallbackRateLimitDecision(target, 60).
		withRejection("tenant rate limit exceeded", map[string]any{"scope": "tenant"})
	rec := httptest.NewRecorder()
	rejectRateLimitedRequest(rec, req, req.Context(), decision)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "60" {
		t.Fatalf("expected 429 with retry header, got %d headers=%#v body=%s", rec.Code, rec.Header(), rec.Body.String())
	}
}

func TestResolveFunctionTargetFromRouteParam(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target, ok := resolveFunctionTarget(r, map[string]int{"generateReport": 1}, "function")
		if !ok || target.key != "rl:fn:generateReport:tenant-1" {
			t.Fatalf("target=%+v ok=%v", target, ok)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	r := chi.NewRouter()
	r.Get("/functions/{fn}", h)
	req := httptest.NewRequest(http.MethodGet, "/functions/generateReport", nil)
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "tenant-1", UserID: "u1"}))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestFunctionRateLimitMiddlewareMemoryRejectsOverLimit(t *testing.T) {
	mw := FunctionRateLimitMiddleware(nil, map[string]int{"expensiveCoverageFn": 1})
	calls := 0
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}))
	do := func() int {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/functions/expensiveCoverageFn", nil)
		req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "tenant-1", UserID: "u1"}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := do(); code != http.StatusOK {
		t.Fatalf("first request status=%d", code)
	}
	if code := do(); code != http.StatusTooManyRequests {
		t.Fatalf("second request status=%d", code)
	}
	if calls != 1 {
		t.Fatalf("handler calls=%d", calls)
	}
}

// The login budget is shared through Redis, so every replica counts against
// the same per-IP limit.
func TestLoginRateLimitMiddleware_SharedAcrossInstances(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	replicaA := LoginRateLimitMiddleware(rdb, 2)(ok)
	replicaB := LoginRateLimitMiddleware(rdb, 2)(ok)
	codes := make([]int, 0, 3)
	for _, h := range []http.Handler{replicaA, replicaB, replicaA} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/public/auth/login", nil)
		req.RemoteAddr = "192.0.2.20:1234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		codes = append(codes, rec.Code)
	}
	if codes[0] != http.StatusOK || codes[1] != http.StatusOK || codes[2] != http.StatusTooManyRequests {
		t.Fatalf("codes = %v, want [200 200 429]", codes)
	}
}

func TestLoginRateLimitMiddleware_FailsClosedWhenRedisUnavailable(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 20 * time.Millisecond})
	defer rdb.Close()
	h := LoginRateLimitMiddleware(rdb, 10)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("login must not run without the rate limiter")
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/public/auth/login", nil)
	req.RemoteAddr = "192.0.2.21:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}
}
