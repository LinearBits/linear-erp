//go:build integration

package app

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Enabling a plugin while the plugin it needs is being disabled: whichever
// toggle comes second sees the first and is refused.
func TestConcurrentTogglesKeepDependenciesMet(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)

	suffix := uuid.NewString()[:8]
	provider, dependent := "toggleprovider"+suffix, "toggledependent"+suffix
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		pluginkit.New(provider).Title("Provider").Provides("toggle.test").Build(),
		pluginkit.New(dependent).Title("Dependent").Requires("toggle.test").Build(),
	})
	if err != nil {
		t.Fatal(err)
	}
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Toggle race", "Toggle race")
	codes := []string{pluginkit.ModuleCodeFor(provider), pluginkit.ModuleCodeFor(dependent)}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM tenant_modules WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(bg, `DELETE FROM modules WHERE code = ANY($1)`, codes)
		_, _ = pool.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	for _, code := range codes {
		if _, err := pool.Exec(ctx, `INSERT INTO modules (id, code, name) VALUES ($1, $2, $2)`, uuid.NewString(), code); err != nil {
			t.Fatal(err)
		}
	}
	handler := newPluginsHandler(host, &mockEnablementReader{}, pool, nil, testAuthz).withTenantToggleAllowList([]string{"*"})
	admin := tenant.Scope{TenantID: tenantID, UserID: "toggle-admin", Role: "tenant_admin"}
	for _, id := range []string{dependent, provider} {
		if w := postToggle(t, handler, id, `{"enabled":false}`, admin); w.Code != http.StatusOK {
			t.Fatalf("disable %s before the race: %d %s", id, w.Code, w.Body.String())
		}
	}
	if w := postToggle(t, handler, provider, `{"enabled":true}`, admin); w.Code != http.StatusOK {
		t.Fatalf("enable provider: %d %s", w.Code, w.Body.String())
	}

	var enable, disable int
	testutil.RunWhileLocked(ctx, t, pool, "plugin_toggle:"+tenantID,
		func() error { enable = postToggle(t, handler, dependent, `{"enabled":true}`, admin).Code; return nil },
		func() error { disable = postToggle(t, handler, provider, `{"enabled":false}`, admin).Code; return nil },
	)
	if min(enable, disable) != http.StatusOK || max(enable, disable) != http.StatusConflict {
		t.Fatalf("enable dependent = %d, disable provider = %d; want one 200 and one 409", enable, disable)
	}
	state, err := queryEnabledPlugins(ctx, pool, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if state[dependent] && !state[provider] {
		t.Fatalf("stored enablement %v has the dependent on without its provider", state)
	}
}
