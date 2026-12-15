package http

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func edgeProxyHeaderList(t *testing.T, src []byte, variable string) []string {
	t.Helper()
	m := regexp.MustCompile(`set \$` + variable + ` "([^"]+)"`).FindSubmatch(src)
	if m == nil {
		t.Fatalf("$%s not found in edge proxy template", variable)
	}
	return lowerSorted(strings.Split(string(m[1]), ","))
}

func lowerSorted(in []string) []string {
	out := make([]string, len(in))
	for i, h := range in {
		out[i] = strings.ToLower(strings.TrimSpace(h))
	}
	slices.Sort(out)
	return out
}

func TestCORSAllowedHeadersMatchEdgeProxy(t *testing.T) {
	src, err := os.ReadFile("../../../../infra/docker/config/nginx/default.conf.template")
	if errors.Is(err, os.ErrNotExist) {
		t.Run("unified ERP HTTP middleware", checkUnifiedCORSHeaders)
		return
	}
	if err != nil {
		t.Fatalf("read edge proxy template: %v", err)
	}
	if got, want := edgeProxyHeaderList(t, src, "cors_allow_headers"), lowerSorted(CORSAllowedHeaders); !slices.Equal(got, want) {
		t.Fatalf("edge $cors_allow_headers = %v\nAPI CORSAllowedHeaders = %v", got, want)
	}
	if got, want := edgeProxyHeaderList(t, src, "cors_expose_headers"), lowerSorted(CORSExposedHeaders); !slices.Equal(got, want) {
		t.Fatalf("edge $cors_expose_headers = %v\nAPI CORSExposedHeaders = %v", got, want)
	}
}

func checkUnifiedCORSHeaders(t *testing.T) {
	handler := corsTestHandler()
	const origin = "https://erp.example.com"
	const endpoint = "/api/v1/entities/Product"
	preflight := httptest.NewRequest(http.MethodOptions, endpoint, nil)
	preflight.Header.Set("Origin", origin)
	preflight.Header.Set("Access-Control-Request-Method", http.MethodPost)
	preflight.Header.Set("Access-Control-Request-Headers", strings.Join(CORSAllowedHeaders, ", "))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, preflight)
	if rec.Code < 200 || rec.Code >= 300 || rec.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Fatalf("preflight rejected: %d %v", rec.Code, rec.Header())
	}
	if got, want := lowerSorted(strings.Split(rec.Header().Get("Access-Control-Allow-Headers"), ",")), lowerSorted(CORSAllowedHeaders); !slices.Equal(got, want) {
		t.Fatalf("preflight headers = %v, want %v", got, want)
	}

	request := httptest.NewRequest(http.MethodPost, endpoint, nil)
	request.Header.Set("Origin", origin)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, request)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Access-Control-Allow-Origin") != origin {
		t.Fatalf("cross-origin response missing: %d %v", rec.Code, rec.Header())
	}
	exposed := strings.Join(rec.Header().Values("Access-Control-Expose-Headers"), ",")
	if got, want := lowerSorted(strings.Split(exposed, ",")), lowerSorted(CORSExposedHeaders); !slices.Equal(got, want) {
		t.Fatalf("response headers = %v, want %v", got, want)
	}
}
