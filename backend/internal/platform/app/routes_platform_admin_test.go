package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Tenant banner routes must not pass through RequirePlatformSuperUser on the
// narrow /api/v1/platform/logging|dlq admin groups.
func TestPlatformStatusBannerRoutes_NotBlockedByPlatformAdminMiddleware(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", time.Hour)
	token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(
		"b8a0a4ec-25b9-5351-b0db-f01f3f8fd899",
		"3fe04af4-c111-55e1-950d-90b8d9fd3534",
		"test.companyadmin@linearbits.com",
		"company_admin",
	))
	if err != nil {
		t.Fatalf("token: %v", err)
	}

	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(platformhttp.AuthMiddleware(jwtMgr))
		r.Use(platformhttp.TenantScopeMiddleware(nil))
		r.Get("/platform/maintenance/active", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	})
	mountPlatformAdminRoutes(r, platformcfgDefaults(), nil, platformhttp.AuthMiddleware(jwtMgr), nil, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/maintenance/active", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code == http.StatusForbidden {
		t.Fatalf("tenant banner route blocked: %s", rec.Body.String())
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func platformcfgDefaults() platformcfg.Config {
	return platformcfg.Config{}
}

func TestPlatformAdminLogging_StillRequiresSuperUser(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", time.Hour)
	token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(
		"b8a0a4ec-25b9-5351-b0db-f01f3f8fd899",
		"3fe04af4-c111-55e1-950d-90b8d9fd3534",
		"test.companyadmin@linearbits.com",
		"company_admin",
	))
	if err != nil {
		t.Fatalf("token: %v", err)
	}

	r := chi.NewRouter()
	mountPlatformAdminRoutes(r, platformcfgDefaults(), nil, platformhttp.AuthMiddleware(jwtMgr), nil, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/logging/level", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for tenant on admin logging route, got %d: %s", rec.Code, rec.Body.String())
	}
}

const enablementTestTenant = "3fe04af4-c111-55e1-950d-90b8d9fd3534"

func requestPlatformEnablement(t *testing.T, pool *mockPool, host *pluginkit.Host, role, tokenTenant, query string) *httptest.ResponseRecorder {
	t.Helper()
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", time.Hour)
	token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(
		"b8a0a4ec-25b9-5351-b0db-f01f3f8fd899", tokenTenant, "fixture@example.test", role,
	))
	if err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	mountPlatformAdminRoutes(r, platformcfgDefaults(), nil, platformhttp.AuthMiddleware(jwtMgr), nil, pool, host)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/plugins/enablement"+query, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestPlatformPluginEnablement_SelectedTenantReturnsEffectiveCatalogue(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{ID: "finance", Title: "Finance", Version: "1.0.0"},
		{ID: "dashboard", Title: "Dashboard", Version: "1.0.0"},
		{ID: "knowledge", Title: "Knowledge", Version: "1.0.0"},
		{ID: "collaboration", Title: "Collaboration", Version: "1.0.0"},
		{ID: "tips", Title: "Tips", Version: "1.0.0", EnabledByDefault: true},
		{ID: "loyalty", Title: "Loyalty", Version: "1.0.0"},
		{ID: "not_initialized", Title: "Not initialized", Version: "1.0.0"},
		{ID: "system", Title: "System", Version: "1.0.0"},
	})
	if err != nil {
		t.Fatal(err)
	}
	pool := &mockPool{
		queryRowFunc: func(_ context.Context, query string, args ...any) pgx.Row {
			if !strings.Contains(query, "FROM tenants WHERE id = $1 AND deleted_at IS NULL") || len(args) != 1 || args[0] != enablementTestTenant {
				t.Fatalf("expected selected live tenant, got query %q and args %v", query, args)
			}
			return mockRow{scanFunc: func(dest ...any) error {
				*dest[0].(*[]string) = []string{"accounting", "core_dashboard", "knowledge_management", "collaboration", "tips", "loyalty", "system"}
				return nil
			}}
		},
		queryFunc: func(_ context.Context, query string, args ...any) (pgx.Rows, error) {
			if !strings.Contains(query, "AND tm.company_id IS NULL") || len(args) != 1 || args[0] != enablementTestTenant {
				t.Fatalf("expected tenant-wide scoping, got query %q and args %v", query, args)
			}
			return &sliceRows{rows: [][]any{
				{"accounting", false, true},
				{"knowledge_management", false, true},
				{"loyalty", true, true},
				{"system", true, true},
				{"unregistered", true, true},
			}}, nil
		},
	}
	rec := requestPlatformEnablement(t, pool, host, "platform_admin", "", "?tenant_id="+enablementTestTenant)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var result struct {
		Data []tenantPluginEnablementRow `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		code, title string
		enabled     bool
		toggle      bool
	}{
		"finance":         {"accounting", "Finance", true, false},
		"dashboard":       {"core_dashboard", "Dashboard", true, false},
		"knowledge":       {"knowledge_management", "Knowledge", false, true},
		"collaboration":   {"collaboration", "Collaboration", true, true},
		"tips":            {"tips", "Tips", false, true},
		"loyalty":         {"loyalty", "Loyalty", true, true},
		"not_initialized": {"not_initialized", "Not initialized", false, false},
	}
	for _, row := range result.Data {
		expected, ok := want[row.PluginID]
		if !ok || row.TenantID != enablementTestTenant || row.ModuleCode != expected.code || row.Title != expected.title || row.Enabled != expected.enabled || row.CanToggle != expected.toggle {
			t.Errorf("unexpected effective row %+v, want %+v", row, expected)
		}
		delete(want, row.PluginID)
	}
	if len(want) != 0 {
		t.Errorf("missing effective rows: %+v", want)
	}
}

func TestPlatformPluginEnablement_RejectsInvalidMissingAndNonOperatorSelections(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{ID: "finance", Title: "Finance", Version: "1.0.0"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, role, tokenTenant, query string
		status, tenantLookups          int
	}{
		{"invalid", "platform_admin", "", "?tenant_id=not-a-uuid", http.StatusBadRequest, 0},
		{"empty", "platform_admin", "", "?tenant_id=", http.StatusBadRequest, 0},
		{"missing", "platform_admin", "", "?tenant_id=" + enablementTestTenant, http.StatusNotFound, 1},
		{"tenant admin", "tenant_admin", enablementTestTenant, "?tenant_id=" + enablementTestTenant, http.StatusForbidden, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lookups := 0
			pool := &mockPool{
				queryRowFunc: func(context.Context, string, ...any) pgx.Row {
					lookups++
					return mockRow{}
				},
				queryFunc: func(context.Context, string, ...any) (pgx.Rows, error) {
					t.Fatal("must not return a catalogue for an invalid, missing, or unauthorized tenant")
					return nil, nil
				},
			}
			rec := requestPlatformEnablement(t, pool, host, tc.role, tc.tokenTenant, tc.query)
			if rec.Code != tc.status || lookups != tc.tenantLookups {
				t.Fatalf("got %d and %d tenant lookups, want %d and %d: %s", rec.Code, lookups, tc.status, tc.tenantLookups, rec.Body.String())
			}
		})
	}
}

func TestPlatformPluginEnablement_NoTenantKeepsLegacyMatrix(t *testing.T) {
	pool := &mockPool{queryFunc: func(_ context.Context, query string, args ...any) (pgx.Rows, error) {
		if !strings.Contains(query, "bool_or(tm.enabled)") || len(args) != 0 {
			t.Fatalf("expected unscoped legacy matrix, got query %q and args %v", query, args)
		}
		return &sliceRows{rows: [][]any{{enablementTestTenant, "accounting", true}}}, nil
	}}
	rec := requestPlatformEnablement(t, pool, nil, "platform_admin", "", "")
	var result struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || len(result.Data) != 1 {
		t.Fatalf("expected 200 with one legacy row, got %d: %s", rec.Code, rec.Body.String())
	}
	row := result.Data[0]
	if len(row) != 3 || row["tenant_id"] != enablementTestTenant || row["module_code"] != "accounting" || row["enabled"] != true {
		t.Fatalf("legacy row changed: %+v", row)
	}
}

func TestWebhookDLQRoutes_Return503WhenDLQUnwired(t *testing.T) {
	r := chi.NewRouter()
	mountDeadLetterRoutes(r, nil)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", rec.Code, rec.Body.String())
	}
}
