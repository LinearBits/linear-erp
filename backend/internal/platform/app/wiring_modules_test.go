package app

import (
	"context"
	"net/http"
	"reflect"
	"runtime"
	"strings"
	"testing"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func TestRunModuleRegistrationHook_ReturnsErrorOnPanic(t *testing.T) {
	err := runModuleRegistrationHook("demo", "RegisterCapabilities", func() {
		panic("boom")
	})
	if err == nil {
		t.Fatal("expected non-nil error when hook panics")
	}
	if !strings.Contains(err.Error(), "demo") || !strings.Contains(err.Error(), "RegisterCapabilities") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunModuleRegistrationHook_NoErrorWhenHookSucceeds(t *testing.T) {
	err := runModuleRegistrationHook("demo", "RegisterMetadata", func() {})
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}

func testAuthMiddleware(next http.Handler) http.Handler {
	return next
}

type allowAllEnablementReader struct{}

func (allowAllEnablementReader) EnabledPlugins(context.Context, string) (map[string]bool, error) {
	return map[string]bool{}, nil
}

func (allowAllEnablementReader) CompanyEnabledPlugins(context.Context, string, string) (map[string]bool, error) {
	return nil, nil
}

func middlewareName(fn func(http.Handler) http.Handler) string {
	return runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name()
}

func TestBuildAuthenticatedMiddleware_Order(t *testing.T) {
	cfg := platformcfg.Config{}
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{ID: "demo", Version: "1.0.0", Title: "Demo"},
	})
	if err != nil {
		t.Fatalf("NewHost: %v", err)
	}

	middlewares, _ := buildAuthenticatedMiddleware(
		cfg,
		nil,
		nil,
		testAuthMiddleware,
		nil,
		nil,
		nil,
		host,
		allowAllEnablementReader{},
		nil,
	)

	got := make([]string, len(middlewares))
	for i, mw := range middlewares {
		got[i] = middlewareName(mw)
	}

	wantInOrder := []string{
		"HostTenantMiddleware",
		"BreakGlassMiddleware",
		"OriginCheckMiddleware",
		"testAuthMiddleware",
		"ActiveUserMiddleware",
		"TenantScopeMiddleware",
		"TenantIPAllowlistMiddleware",
		"SignInRulesMiddleware",
		"RequireTenantContext",
		"ValidateCompanyScope",
		"APIKeyRateLimitMiddleware",
		"PluginGatingMiddleware",
	}

	if len(got) != len(wantInOrder) {
		t.Fatalf("unexpected middleware count: got %d want %d\n%s", len(got), len(wantInOrder), strings.Join(got, "\n"))
	}
	for i, want := range wantInOrder {
		if !strings.Contains(got[i], want) {
			t.Fatalf("middleware[%d] = %q, want substring %q", i, got[i], want)
		}
	}
}
