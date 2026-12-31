package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMatchWildcardOrigin(t *testing.T) {
	tests := []struct {
		name         string
		origin       string
		schemeSuffix string
		want         bool
	}{
		// --- Positive cases: legitimate tenant subdomains ---
		{
			name:         "tenant subdomain matches",
			origin:       "https://tenant.myapp.com",
			schemeSuffix: "https://.myapp.com",
			want:         true,
		},
		{
			name:         "multi-segment tenant matches",
			origin:       "https://acme-corp.myapp.com",
			schemeSuffix: "https://.myapp.com",
			want:         true,
		},
		{
			name:         "deep nested subdomain matches",
			origin:       "https://sub.tenant.myapp.com",
			schemeSuffix: "https://.myapp.com",
			want:         true,
		},
		{
			name:         "linearbits tenant matches",
			origin:       "https://acme.linearbits.com",
			schemeSuffix: "https://.linearbits.com",
			want:         true,
		},

		// --- Negative cases: attack vectors ---
		{
			name:         "evil prefix attack — evilmyapp.com must not match",
			origin:       "https://evilmyapp.com",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
		{
			name:         "evil prefix attack — attackermyapp.com",
			origin:       "https://attackermyapp.com",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
		{
			name:         "bare base domain must not match (no subdomain prefix)",
			origin:       "https://myapp.com",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
		{
			name:         "wrong scheme (http vs https) must not match",
			origin:       "http://tenant.myapp.com",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
		{
			name:         "path injection attack — origin with path must not match",
			origin:       "https://tenant.myapp.com/evil",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
		{
			name:         "empty origin must not match",
			origin:       "",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
		{
			name:         "malformed schemeSuffix without :// must not match",
			origin:       "https://tenant.myapp.com",
			schemeSuffix: "myapp.com",
			want:         false,
		},
		{
			name:         "cross-domain evil — evil.com claiming to end with myapp.com via prefix manipulation",
			origin:       "https://evil.com.myapp.com.evil.com",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
		{
			name:         "userinfo injection rejected",
			origin:       "https://user@tenant.myapp.com",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
		{
			name:         "query injection rejected",
			origin:       "https://tenant.myapp.com?x=1",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
		{
			name:         "fragment injection rejected",
			origin:       "https://tenant.myapp.com#frag",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
		{
			name:         "backslash injection rejected",
			origin:       "https://evil.com\\@tenant.myapp.com",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
		{
			name:         "unexpected port rejected",
			origin:       "https://tenant.myapp.com:8443",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
		{
			name:         "invalid leading hyphen DNS label rejected",
			origin:       "https://-bad.myapp.com",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
		{
			name:         "empty DNS label rejected",
			origin:       "https://a..myapp.com",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
		{
			name:         "leading dot rejected",
			origin:       "https://.tenant.myapp.com",
			schemeSuffix: "https://.myapp.com",
			want:         false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := MatchWildcardOrigin(tc.origin, tc.schemeSuffix)
			if got != tc.want {
				t.Errorf("MatchWildcardOrigin(%q, %q) = %v, want %v", tc.origin, tc.schemeSuffix, got, tc.want)
			}
		})
	}
}

func TestSplitCORSOrigins(t *testing.T) {
	origins := []string{
		"https://app.linearbits.com",
		"https://*.linearbits.com",
		"http://localhost:5173",
		"https://*.staging.example.com",
	}

	exact, wildcards := SplitCORSOrigins(origins)

	if len(exact) != 2 {
		t.Errorf("expected 2 exact origins, got %d: %v", len(exact), exact)
	}
	if len(wildcards) != 2 {
		t.Errorf("expected 2 wildcard suffixes, got %d: %v", len(wildcards), wildcards)
	}

	// Verify the wildcard suffix format: scheme + domain-with-leading-dot
	for _, w := range wildcards {
		if len(w) < 10 {
			t.Errorf("wildcard suffix looks too short: %q", w)
		}
	}

	// Verify a known suffix resolves correctly
	if !MatchWildcardOrigin("https://tenant.linearbits.com", wildcards[0]) {
		t.Errorf("expected tenant.linearbits.com to match wildcard suffix %q", wildcards[0])
	}
}

func TestNewOriginMatcher_LoopbackOnlyInDevelopment(t *testing.T) {
	allowed := []string{"http://localhost:5174", "https://app.example.com", "https://*.example.com"}

	t.Setenv("APP_ENV", "development")
	dev := NewOriginMatcher(allowed)
	for _, origin := range []string{
		"http://127.0.0.1:5174",
		"http://localhost:5187",
		"http://noor.localhost:5174",
		"http://[::1]:8091",
		"HTTPS://APP.EXAMPLE.COM/",
		"https://noor.example.com",
	} {
		if !dev(origin) {
			t.Errorf("development: expected %q to be allowed", origin)
		}
	}
	for _, origin := range []string{"", "null", "http://evil.com", "http://ahmeds-m.local:5174", "file://localhost", "https://example.com"} {
		if dev(origin) {
			t.Errorf("development: expected %q to be rejected", origin)
		}
	}

	t.Setenv("APP_ENV", "production")
	prod := NewOriginMatcher(allowed)
	if !prod("http://localhost:5174") {
		t.Error("production: an origin listed exactly must be allowed")
	}
	for _, origin := range []string{"http://127.0.0.1:5174", "http://noor.localhost:5174", "http://localhost:5187"} {
		if prod(origin) {
			t.Errorf("production: expected unlisted loopback origin %q to be rejected", origin)
		}
	}
}

func TestIsDangerousCORSWildcard(t *testing.T) {
	dangerous := []string{"*", "https://*", "http://*"}
	for _, origin := range dangerous {
		if !IsDangerousCORSWildcard(origin) {
			t.Errorf("expected %q to be dangerous", origin)
		}
	}
	safe := []string{
		"https://app.linearbits.com",
		"https://*.linearbits.com",
		"http://localhost:5173",
	}
	for _, origin := range safe {
		if IsDangerousCORSWildcard(origin) {
			t.Errorf("expected %q to be allowed tenant-scoped or exact origin", origin)
		}
	}
}

func TestValidateCORSOriginsForProduction_RejectsBareWildcard(t *testing.T) {
	if err := ValidateCORSOriginsForProduction([]string{"https://app.example.com", "*"}, false); err == nil {
		t.Fatal("expected production validation error for bare wildcard")
	}
	if err := ValidateCORSOriginsForProduction([]string{"*"}, true); err != nil {
		t.Fatalf("development should allow operator override, got %v", err)
	}
}

func TestCommonMiddleware_ProductionRejectsDangerousCORSWildcard(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := CommonMiddleware(MiddlewareConfig{
		CORSOrigins:   []string{"*"},
		IsDevelopment: false,
	})(next)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("expected no ACAO header for dangerous production wildcard config, got %q", rec.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestCommonMiddleware_AllowsSentryDistributedTracingHeaders(t *testing.T) {
	handler := CommonMiddleware(MiddlewareConfig{
		CORSOrigins:   []string{"https://erp.example.com"},
		IsDevelopment: false,
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodOptions, "/api/orders", nil)
	req.Header.Set("Origin", "https://erp.example.com")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	req.Header.Set("Access-Control-Request-Headers", "sentry-trace,baggage")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	allowed := strings.ToLower(rec.Header().Get("Access-Control-Allow-Headers"))
	if !strings.Contains(allowed, "sentry-trace") || !strings.Contains(allowed, "baggage") {
		t.Fatalf("Sentry tracing headers not allowed: %q", allowed)
	}
}
