package app

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// togglePolicyPool answers the queries a toggle issues for a plugin with no
// stored enablement row, in both the tenant-wide and the company-scoped path.
func togglePolicyPool() *mockPool {
	return &mockPool{
		queryRowFunc: func(_ context.Context, sql string, args ...any) pgx.Row {
			switch {
			case strings.Contains(sql, "SELECT id FROM modules"):
				return mockRow{scanFunc: func(dest ...any) error {
					*(dest[0].(*string)) = "module-uuid-1"
					return nil
				}}
			case strings.Contains(sql, "FROM companies"):
				return mockRow{scanFunc: func(dest ...any) error {
					*(dest[0].(*bool)) = true
					return nil
				}}
			case strings.Contains(sql, "SELECT id, enabled FROM tenant_modules"):
				return mockRow{scanFunc: func(...any) error { return pgx.ErrNoRows }}
			case strings.Contains(sql, "INSERT INTO tenant_modules"):
				return mockRow{scanFunc: func(dest ...any) error {
					*(dest[0].(*bool)) = args[4].(bool)
					return nil
				}}
			}
			return mockRow{}
		},
	}
}

func togglePolicyHost(t *testing.T) *pluginkit.Host {
	t.Helper()
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{ID: "crm", Title: "CRM", Version: "1.0.0"},
		{ID: "loyalty", Title: "Loyalty", Version: "1.0.0"},
		{ID: "inventory", Title: "Inventory", Version: "1.0.0", Core: true, EnabledByDefault: true},
		{ID: "workflow", Title: "Workflow", Version: "1.0.0", Core: true, EnabledByDefault: true},
		{ID: "catalog", Title: "Catalog", Version: "1.0.0", Core: true, EnabledByDefault: true},
	})
	if err != nil {
		t.Fatalf("new host: %v", err)
	}
	return host
}

func postToggle(t *testing.T, h *pluginsHandler, pluginID, body string, scope tenant.Scope) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	r.Post("/plugins/toggle/{id}", h.handleToggle)
	req := httptest.NewRequest(http.MethodPost, "/plugins/toggle/"+pluginID, bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenant.WithScope(context.Background(), scope))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestPluginsHandler_ToggleEditionPolicy(t *testing.T) {
	const deniedMsg = errModuleNotInEdition
	owner := tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin"}
	companyOwner := tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"}
	platformAdmin := tenant.Scope{TenantID: "t1", UserID: "u2", Role: "platform_admin"}
	platformAdminInCompany := tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u2", Role: "platform_admin"}

	tests := []struct {
		name      string
		allow     []string
		pluginID  string
		body      string
		scope     tenant.Scope
		wantCode  int
		wantInMsg string
	}{
		{"default denies enable", nil, "crm", `{"enabled":true}`, owner, http.StatusForbidden, deniedMsg},
		{"first bare flip disables an app outside the allow-list", nil, "crm", ``, owner, http.StatusOK, `"enabled":false`},
		{"default denies company-scoped enable", nil, "crm", `{"enabled":true}`, companyOwner, http.StatusForbidden, deniedMsg},
		{"allow-listed plugin may be enabled", []string{"crm"}, "crm", `{"enabled":true}`, owner, http.StatusOK, ""},
		{"allow-listed plugin may be enabled per company", []string{"crm"}, "crm", `{"enabled":true}`, companyOwner, http.StatusOK, ""},
		{"other plugin stays denied", []string{"crm"}, "loyalty", `{"enabled":true}`, owner, http.StatusForbidden, deniedMsg},
		{"allow-list match ignores case and spaces", []string{" CRM "}, "crm", `{"enabled":true}`, owner, http.StatusOK, ""},
		{"wildcard allows any optional plugin", []string{"*"}, "loyalty", `{"enabled":true}`, owner, http.StatusOK, ""},
		{"explicit disable is always allowed", nil, "crm", `{"enabled":false}`, owner, http.StatusOK, ""},
		{"explicit company disable is always allowed", nil, "crm", `{"enabled":false}`, companyOwner, http.StatusOK, ""},
		{"platform admin bypasses the allow-list", nil, "crm", `{"enabled":true}`, platformAdmin, http.StatusOK, ""},
		{"platform admin bypasses it per company", nil, "crm", `{"enabled":true}`, platformAdminInCompany, http.StatusOK, ""},
		{"essential module never toggles", []string{"*"}, "inventory", `{"enabled":false}`, owner, http.StatusForbidden, "always on"},
		{"essential workflow never toggles", []string{"*"}, "workflow", `{"enabled":false}`, owner, http.StatusForbidden, "always on"},
		{"provider module never toggles, even for platform admin", []string{"*"}, "catalog", `{"enabled":false}`, platformAdmin, http.StatusForbidden, "built-in service"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newPluginsHandler(togglePolicyHost(t), &mockEnablementReader{}, togglePolicyPool(), nil, testAuthz).
				withTenantToggleAllowList(tc.allow)
			w := postToggle(t, h, tc.pluginID, tc.body, tc.scope)
			if w.Code != tc.wantCode {
				t.Fatalf("expected %d, got %d: %s", tc.wantCode, w.Code, w.Body.String())
			}
			if tc.wantInMsg != "" && !strings.Contains(w.Body.String(), tc.wantInMsg) {
				t.Fatalf("expected body to contain %q, got %s", tc.wantInMsg, w.Body.String())
			}
		})
	}
}

func TestPluginsHandler_ToggleEditionPolicyDeniesBareFlipOfDisabledApp(t *testing.T) {
	pool := togglePolicyPool()
	inner := pool.queryRowFunc
	pool.queryRowFunc = func(ctx context.Context, sql string, args ...any) pgx.Row {
		if strings.Contains(sql, "SELECT id, enabled FROM tenant_modules") {
			return mockRow{scanFunc: func(dest ...any) error {
				*dest[0].(*string) = "tenant-module-uuid-1"
				*dest[1].(*bool) = false
				return nil
			}}
		}
		return inner(ctx, sql, args...)
	}
	h := newPluginsHandler(togglePolicyHost(t), &mockEnablementReader{}, pool, nil, testAuthz)
	w := postToggle(t, h, "crm", "", tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin"})
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), errModuleNotInEdition) {
		t.Fatalf("expected edition denial on re-enable, got %d: %s", w.Code, w.Body.String())
	}
}

func TestPluginsHandler_ToggleEditionPolicyWritesNothingWhenDenied(t *testing.T) {
	pool := togglePolicyPool()
	wrote := false
	inner := pool.queryRowFunc
	pool.queryRowFunc = func(ctx context.Context, sql string, args ...any) pgx.Row {
		if strings.Contains(sql, "INSERT INTO tenant_modules") {
			wrote = true
		}
		return inner(ctx, sql, args...)
	}
	h := newPluginsHandler(togglePolicyHost(t), &mockEnablementReader{}, pool, nil, testAuthz)
	w := postToggle(t, h, "crm", `{"enabled":true}`, tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", w.Code, w.Body.String())
	}
	if wrote {
		t.Fatal("a denied toggle must not write tenant_modules")
	}
}

func TestTenantMayEnable_ShopEditionAllowsPayrollButRestrictsLoyalty(t *testing.T) {
	h := (&pluginsHandler{}).withTenantToggleAllowList(nil)
	if !h.tenantMayEnable("payroll") {
		t.Error("payroll must be enableable in the shop edition")
	}
	if h.tenantMayEnable("loyalty") {
		t.Error("loyalty must stay outside the shop edition")
	}
}

// An app the tenant's plan includes can be turned back on after it was turned
// off, without an allow-list entry.
func TestPluginsHandler_ToggleAppIncludedInPlan(t *testing.T) {
	pool := togglePolicyPool()
	inner := pool.queryRowFunc
	pool.queryRowFunc = func(ctx context.Context, sql string, args ...any) pgx.Row {
		if strings.Contains(sql, "included_modules") {
			return mockRow{scanFunc: func(dest ...any) error {
				*(dest[0].(*[]byte)) = []byte(`["loyalty"]`)
				return nil
			}}
		}
		return inner(ctx, sql, args...)
	}
	h := newPluginsHandler(togglePolicyHost(t), &mockEnablementReader{}, pool, nil, testAuthz)
	owner := tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin"}
	if w := postToggle(t, h, "loyalty", `{"enabled":true}`, owner); w.Code != http.StatusOK {
		t.Fatalf("an app in the plan: %d %s", w.Code, w.Body.String())
	}
	if w := postToggle(t, h, "crm", `{"enabled":true}`, owner); w.Code != http.StatusForbidden {
		t.Fatalf("an app outside the plan: %d %s", w.Code, w.Body.String())
	}
}

func TestPluginsHandler_PlatformOwnerAndSystemTenantAlwaysMayEnable(t *testing.T) {
	h := newPluginsHandler(togglePolicyHost(t), &mockEnablementReader{}, togglePolicyPool(), nil, testAuthz)
	ownerScope := tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin", PlatformOwner: true}
	if w := postToggle(t, h, "crm", `{"enabled":true}`, ownerScope); w.Code != http.StatusOK {
		t.Fatalf("platform owner enabling optional app: %d %s", w.Code, w.Body.String())
	}
	systemScope := tenant.Scope{TenantID: tenant.SystemTenantID, UserID: "u2", Role: "tenant_admin"}
	if w := postToggle(t, h, "loyalty", `{"enabled":true}`, systemScope); w.Code != http.StatusOK {
		t.Fatalf("system tenant enabling optional app: %d %s", w.Code, w.Body.String())
	}
}
