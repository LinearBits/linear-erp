package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// testAuthorizationPort is a minimal plugincaps.AuthorizationPort backed
// directly by platform/authcore's context-scoped RBAC resolution, used only
// so these unit tests can exercise real allow/deny decisions without standing
// up a full pluginkit.Host capability registry (these tests build a bare
// host with no auth capability bound).
type testAuthorizationPort struct{}

func (testAuthorizationPort) Authorize(ctx context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	if err := platformauth.CheckPermission(ctx, req.Resource, platformauth.Action(req.Action)); err != nil {
		return plugincaps.AuthorizeResult{Allowed: false, Reason: err.Error()}
	}
	return plugincaps.AuthorizeResult{Allowed: true}
}

func (testAuthorizationPort) CheckPermission(ctx context.Context, resource, action string) error {
	return platformauth.CheckPermission(ctx, resource, platformauth.Action(action))
}

func (testAuthorizationPort) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	limits, err := platformauth.CheckPermissionWithLimits(ctx, resource, platformauth.Action(action))
	if err != nil {
		return plugincaps.RoleLimits{}, err
	}
	return plugincaps.RoleLimits{
		MaxDiscountPercent: limits.MaxDiscountPercent,
		CanVoidSale:        limits.CanVoidSale,
		CanRefund:          limits.CanRefund,
		MaxRefundAmount:    limits.MaxRefundAmount,
		CanAdjustStock:     limits.CanAdjustStock,
		MaxStockAdjustment: limits.MaxStockAdjustment,
		CanApproveOrders:   limits.CanApproveOrders,
		CanManageUsers:     limits.CanManageUsers,
		CanExportData:      limits.CanExportData,
		CanConfigureSystem: limits.CanConfigureSystem,
	}, nil
}

func (testAuthorizationPort) GetPermissions(ctx context.Context, userID, tenantID string) ([]string, error) {
	return nil, nil
}

func (testAuthorizationPort) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	return platformauth.PassesDataScope(ctx, entity, item)
}

func (testAuthorizationPort) StripUnpermittedFields(
	ctx context.Context,
	entity string,
	data map[string]any,
	action string,
) map[string]any {
	return platformauth.StripUnpermittedFields(ctx, entity, data, platformauth.Action(action))
}

func (testAuthorizationPort) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return platformauth.StripReadRestrictedFields(ctx, entity, item)
}

func (testAuthorizationPort) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return platformauth.ApplyDataScopeToFilters(ctx, entity, filters)
}

var testAuthz plugincaps.AuthorizationPort = testAuthorizationPort{}

// mockRow implements pgx.Row
type mockRow struct {
	scanFunc func(dest ...any) error
}

func (r mockRow) Scan(dest ...any) error {
	if r.scanFunc == nil {
		return pgx.ErrNoRows
	}
	return r.scanFunc(dest...)
}

type mockPool struct {
	queryRowFunc func(ctx context.Context, sql string, args ...any) pgx.Row
	execFunc     func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	queryFunc    func(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (m *mockPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if m.queryRowFunc != nil {
		return m.queryRowFunc(ctx, sql, args...)
	}
	return mockRow{}
}

func (m *mockPool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if m.execFunc != nil {
		return m.execFunc(ctx, sql, args...)
	}
	return pgconn.NewCommandTag(""), nil
}

func (m *mockPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if m.queryFunc != nil {
		return m.queryFunc(ctx, sql, args...)
	}
	return nil, nil
}

func (m *mockPool) Begin(ctx context.Context) (pgx.Tx, error) {
	return &mockTx{pool: m}, nil
}

func (m *mockPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return m.Begin(ctx)
}

type mockTx struct {
	pool   *mockPool
	commit bool
}

func (t *mockTx) Begin(ctx context.Context) (pgx.Tx, error) { return t, nil }
func (t *mockTx) Commit(ctx context.Context) error {
	t.commit = true
	return nil
}
func (t *mockTx) Rollback(ctx context.Context) error { return nil }
func (t *mockTx) CopyFrom(ctx context.Context, tableName pgx.Identifier, columnNames []string, rowSrc pgx.CopyFromSource) (int64, error) {
	return 0, errors.New("not implemented")
}
func (t *mockTx) SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults {
	return nil
}
func (t *mockTx) LargeObjects() pgx.LargeObjects { return pgx.LargeObjects{} }
func (t *mockTx) Prepare(ctx context.Context, name, sql string) (*pgconn.StatementDescription, error) {
	return nil, errors.New("not implemented")
}
func (t *mockTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if t.pool != nil {
		return t.pool.Query(ctx, sql, args...)
	}
	return nil, nil
}
func (t *mockTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if t.pool != nil {
		return t.pool.QueryRow(ctx, sql, args...)
	}
	return mockRow{}
}
func (t *mockTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if t.pool != nil {
		return t.pool.Exec(ctx, sql, args...)
	}
	return pgconn.NewCommandTag(""), nil
}
func (t *mockTx) Conn() *pgx.Conn { return nil }

type mockEnablementReader struct {
	enabledPluginsFunc func(ctx context.Context, tenantID string) (map[string]bool, error)
}

func (m *mockEnablementReader) EnabledPlugins(ctx context.Context, tenantID string) (map[string]bool, error) {
	if m.enabledPluginsFunc != nil {
		return m.enabledPluginsFunc(ctx, tenantID)
	}
	return nil, nil
}

func (m *mockEnablementReader) CompanyEnabledPlugins(_ context.Context, _, _ string) (map[string]bool, error) {
	return nil, nil
}

func TestPluginsHandler_ListEnablementReaderError(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{ID: "feature_plugin", Title: "Feature", Version: "1.0.0", EnabledByDefault: true},
	})
	if err != nil {
		t.Fatalf("new host: %v", err)
	}
	reader := &mockEnablementReader{
		enabledPluginsFunc: func(context.Context, string) (map[string]bool, error) {
			return nil, errors.New("db unavailable")
		},
	}
	handler := newPluginsHandler(host, reader, &mockPool{}, nil, testAuthz)
	r := chi.NewRouter()
	r.Get("/plugins", handler.handleList)

	req := httptest.NewRequest(http.MethodGet, "/plugins", nil)
	req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "test-tenant",
		UserID:   "user-1",
		Role:     "tenant_admin",
	}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", w.Code, w.Body.String())
	}
}

func TestPluginsHandler_ListNilHostReturns503(t *testing.T) {
	handler := newPluginsHandler(nil, nil, nil, nil, testAuthz)
	r := chi.NewRouter()
	r.Get("/plugins", handler.handleList)

	req := httptest.NewRequest(http.MethodGet, "/plugins", nil)
	req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "test-tenant",
		UserID:   "user-1",
		Role:     "tenant_admin",
	}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", w.Code, w.Body.String())
	}
}

func TestQueryEnabledPlugins_RecoversStaleModuleForeignKeyByCode(t *testing.T) {
	pool := &mockPool{
		queryFunc: func(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
			if len(args) != 1 || args[0] != "tenant-1" {
				t.Fatalf("unexpected query args: %#v", args)
			}
			if !strings.Contains(sql, "LEFT JOIN modules current_by_code") ||
				!strings.Contains(sql, "current_by_code.code = tm.module_code") {
				t.Fatalf("enablement query must recover a stale module_id through module_code: %s", sql)
			}
			return &sliceRows{rows: [][]any{{"crm", true, true}}}, nil
		},
	}

	enabled, err := queryEnabledPlugins(context.Background(), pool, "tenant-1")
	if err != nil {
		t.Fatalf("queryEnabledPlugins: %v", err)
	}
	if !enabled["crm"] {
		t.Fatalf("CRM should remain enabled when its tenant row points to a replaced module row: %#v", enabled)
	}
}

func TestPluginsHandler_ToggleEmptyJSONBodyUsesFlip(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{ID: "feature_plugin", Title: "Feature Plugin", Version: "1.0.0", EnabledByDefault: false},
	})
	if err != nil {
		t.Fatalf("new host: %v", err)
	}
	dbMock := &mockPool{
		queryRowFunc: func(ctx context.Context, sql string, args ...any) pgx.Row {
			if strings.Contains(sql, "SELECT id FROM modules") {
				return mockRow{scanFunc: func(dest ...any) error {
					*(dest[0].(*string)) = "module-uuid-1"
					return nil
				}}
			}
			if strings.Contains(sql, "SELECT id, enabled FROM tenant_modules") {
				return mockRow{scanFunc: func(dest ...any) error {
					return pgx.ErrNoRows
				}}
			}
			if strings.Contains(sql, "INSERT INTO tenant_modules") {
				return mockRow{scanFunc: func(dest ...any) error {
					*(dest[0].(*bool)) = true
					return nil
				}}
			}
			return mockRow{}
		},
	}
	handler := newPluginsHandler(host, &mockEnablementReader{}, dbMock, nil, testAuthz).withTenantToggleAllowList([]string{"*"})
	r := chi.NewRouter()
	r.Post("/plugins/toggle/{id}", handler.handleToggle)

	req := httptest.NewRequest(http.MethodPost, "/plugins/toggle/feature_plugin", bytes.NewReader([]byte("")))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "test-tenant",
		UserID:   "user-1",
		Role:     "tenant_admin",
	}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
}

// A bare flip (no JSON body) on a plugin matches ShopModuleEnabledByDefault:
// an optional app not in shopDefaultOnIDs starts off (so a bare flip turns it ON),
// while a shopDefaultOnIDs app starts on (so a bare flip turns it OFF).
func TestPluginsHandler_ToggleFlipHonoursEnabledByDefault(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{ID: "default_on_plugin", Title: "Default On", Version: "1.0.0", EnabledByDefault: true},
	})
	if err != nil {
		t.Fatalf("new host: %v", err)
	}
	var insertedEnabled *bool
	dbMock := &mockPool{
		queryRowFunc: func(ctx context.Context, sql string, args ...any) pgx.Row {
			if strings.Contains(sql, "SELECT id FROM modules") {
				return mockRow{scanFunc: func(dest ...any) error {
					*(dest[0].(*string)) = "module-uuid-1"
					return nil
				}}
			}
			if strings.Contains(sql, "SELECT id, enabled FROM tenant_modules") {
				return mockRow{scanFunc: func(dest ...any) error {
					return pgx.ErrNoRows
				}}
			}
			if strings.Contains(sql, "INSERT INTO tenant_modules") {
				v := args[4].(bool)
				insertedEnabled = &v
				return mockRow{scanFunc: func(dest ...any) error {
					*(dest[0].(*bool)) = v
					return nil
				}}
			}
			return mockRow{}
		},
	}
	handler := newPluginsHandler(host, &mockEnablementReader{}, dbMock, nil, testAuthz).withTenantToggleAllowList([]string{"*"})
	r := chi.NewRouter()
	r.Post("/plugins/toggle/{id}", handler.handleToggle)

	req := httptest.NewRequest(http.MethodPost, "/plugins/toggle/default_on_plugin", nil)
	req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "test-tenant",
		UserID:   "user-1",
		Role:     "tenant_admin",
	}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if insertedEnabled == nil {
		t.Fatal("expected an INSERT into tenant_modules")
	}
	if !*insertedEnabled {
		t.Fatal("bare flip on a shop-default-off optional plugin must write enabled=true (enable), wrote false")
	}
	var resp struct {
		Data struct {
			Enabled bool `json:"enabled"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !resp.Data.Enabled {
		t.Fatal("response should report the shop-default-off plugin as enabled after the flip")
	}
}

func TestPluginsHandler_List(t *testing.T) {
	manifests := []pluginkit.Manifest{
		{
			ID:               "core_plugin",
			Title:            "Core Plugin",
			Version:          "1.0.0",
			Core:             true,
			EnabledByDefault: true,
		},
		{
			ID:               "feature_plugin",
			Title:            "Feature Plugin",
			Version:          "1.0.0",
			Core:             false,
			EnabledByDefault: false,
		},
	}
	host, err := pluginkit.NewHost(manifests)
	if err != nil {
		t.Fatalf("new host: %v", err)
	}

	reader := &mockEnablementReader{
		enabledPluginsFunc: func(ctx context.Context, tenantID string) (map[string]bool, error) {
			// "core_plugin" is a manifest-Core plugin that is neither a shop-essential
			// nor shop-provider app (cf. the real "manufacturing" module), so per
			// pluginkit.IsModuleEnabled it defaults OFF for a tenant without an
			// explicit tenant_modules row (see pluginkit.TestCompanyModuleIsolation).
			// An explicit override models that row.
			return map[string]bool{"core_plugin": true, "feature_plugin": true}, nil
		},
	}

	handler := newPluginsHandler(host, reader, &mockPool{}, nil, testAuthz).withTenantToggleAllowList([]string{"feature_plugin"})

	r := chi.NewRouter()
	r.Get("/plugins", handler.handleList)

	req := httptest.NewRequest(http.MethodGet, "/plugins", nil)
	req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "test-tenant",
		UserID:   "user-1",
		Role:     "tenant_admin",
	}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	var resp struct {
		Data struct {
			Plugins []struct {
				ID        string `json:"id"`
				Enabled   bool   `json:"enabled"`
				Core      bool   `json:"core"`
				ShopRole  string `json:"shopRole"`
				CanEnable bool   `json:"can_enable"`
			} `json:"plugins"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(resp.Data.Plugins) != 2 {
		t.Fatalf("expected 2 plugins, got %d", len(resp.Data.Plugins))
	}

	for _, p := range resp.Data.Plugins {
		if p.ID == "core_plugin" && !p.Enabled {
			t.Errorf("core plugin should be enabled")
		}
		if p.ID == "feature_plugin" && !p.Enabled {
			t.Errorf("feature plugin should be enabled via mock enablement reader")
		}
		if p.ID == "core_plugin" && (p.Core || p.ShopRole != pluginkit.ShopRoleOptional) {
			t.Errorf("non-essential core_plugin shopRole=%s core=%v", p.ShopRole, p.Core)
		}
		if p.ID == "feature_plugin" && p.ShopRole != pluginkit.ShopRoleOptional {
			t.Errorf("feature_plugin shopRole=%s", p.ShopRole)
		}
		// The edition allow-list decides what a tenant admin may turn on.
		if p.ID == "feature_plugin" && !p.CanEnable {
			t.Errorf("allow-listed feature_plugin should be enableable")
		}
		if p.ID == "core_plugin" && p.CanEnable {
			t.Errorf("core_plugin is not allow-listed and should not be enableable")
		}
	}
}

func TestPluginsHandler_Toggle(t *testing.T) {
	manifests := []pluginkit.Manifest{
		{
			ID:               "inventory",
			Title:            "Inventory",
			Version:          "1.0.0",
			Core:             true,
			EnabledByDefault: true,
		},
		{
			ID:               "core_plugin",
			Title:            "Core Plugin",
			Version:          "1.0.0",
			Core:             true,
			EnabledByDefault: true,
		},
		{
			ID:               "feature_plugin",
			Title:            "Feature Plugin",
			Version:          "1.0.0",
			Core:             false,
			EnabledByDefault: false,
		},
	}
	host, err := pluginkit.NewHost(manifests)
	if err != nil {
		t.Fatalf("new host: %v", err)
	}

	t.Run("Essential shop plugin cannot be disabled", func(t *testing.T) {
		handler := newPluginsHandler(host, &mockEnablementReader{}, &mockPool{}, nil, testAuthz)
		r := chi.NewRouter()
		r.Post("/plugins/toggle/{id}", handler.handleToggle)

		req := httptest.NewRequest(http.MethodPost, "/plugins/toggle/inventory", nil)
		req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "test-tenant",
			UserID:   "user-1",
			Role:     "tenant_admin",
		}))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("Toggle non-core when mapping does not exist", func(t *testing.T) {
		dbMock := &mockPool{}
		var (
			execSql  string
			execArgs []any
		)
		dbMock.queryRowFunc = func(ctx context.Context, sql string, args ...any) pgx.Row {
			if strings.Contains(sql, "SELECT id FROM modules") {
				return mockRow{
					scanFunc: func(dest ...any) error {
						idPtr := dest[0].(*string)
						*idPtr = "module-uuid-1"
						return nil
					},
				}
			}
			if strings.Contains(sql, "SELECT id, enabled FROM tenant_modules") {
				// simulate row not existing
				return mockRow{
					scanFunc: func(dest ...any) error {
						return pgx.ErrNoRows
					},
				}
			}
			if strings.Contains(sql, "INSERT INTO tenant_modules") {
				// The upsert now runs via QueryRow ... RETURNING enabled.
				execSql = sql
				execArgs = args
				return mockRow{
					scanFunc: func(dest ...any) error {
						enabledPtr := dest[0].(*bool)
						*enabledPtr = args[4].(bool) // RETURNING the inserted enabled value
						return nil
					},
				}
			}
			return mockRow{}
		}

		handler := newPluginsHandler(host, &mockEnablementReader{}, dbMock, nil, testAuthz).withTenantToggleAllowList([]string{"*"})
		r := chi.NewRouter()
		r.Post("/plugins/toggle/{id}", handler.handleToggle)

		req := httptest.NewRequest(http.MethodPost, "/plugins/toggle/feature_plugin", nil)
		req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "test-tenant",
			UserID:   "user-1",
			Role:     "tenant_admin",
		}))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", w.Code, w.Body.String())
		}

		var resp struct {
			Data struct {
				ID      string `json:"id"`
				Enabled bool   `json:"enabled"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}

		if resp.Data.ID != "feature_plugin" || !resp.Data.Enabled {
			t.Errorf("expected toggle on, got %+v", resp.Data)
		}

		if !strings.Contains(execSql, "INSERT INTO tenant_modules") {
			t.Errorf("expected INSERT statement, got: %s", execSql)
		}
		if !strings.Contains(execSql, "module_code") || !strings.Contains(execSql, "status") {
			t.Errorf("expected INSERT with module_code and status, got: %s", execSql)
		}
		if execArgs[1] != "test-tenant" || execArgs[2] != "module-uuid-1" || execArgs[3] != "feature_plugin" || execArgs[4] != true {
			t.Errorf("unexpected exec args: %v", execArgs)
		}
		if execArgs[5] == nil || execArgs[6] == nil {
			t.Errorf("expected status and subscription_type for enable insert, got: %v", execArgs)
		}
	})

	t.Run("Toggle non-core when mapping exists", func(t *testing.T) {
		dbMock := &mockPool{}
		dbMock.queryRowFunc = func(ctx context.Context, sql string, args ...any) pgx.Row {
			if strings.Contains(sql, "SELECT id FROM modules") {
				return mockRow{
					scanFunc: func(dest ...any) error {
						idPtr := dest[0].(*string)
						*idPtr = "module-uuid-1"
						return nil
					},
				}
			}
			if strings.Contains(sql, "SELECT id, enabled FROM tenant_modules") {
				// simulate row exists with enabled = true
				return mockRow{
					scanFunc: func(dest ...any) error {
						idPtr := dest[0].(*string)
						enabledPtr := dest[1].(*bool)
						*idPtr = "tenant-module-uuid-1"
						*enabledPtr = true
						return nil
					},
				}
			}
			return mockRow{}
		}

		var (
			execSql  string
			execArgs []any
		)
		var auditArgs []any
		dbMock.execFunc = func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			if strings.Contains(sql, "INSERT INTO audit_logs") {
				auditArgs = args
				return pgconn.NewCommandTag("INSERT 0 1"), nil
			}
			if strings.Contains(sql, "pg_notify") {
				return pgconn.NewCommandTag("SELECT 1"), nil
			}
			execSql = sql
			execArgs = args
			return pgconn.NewCommandTag("UPDATE 1"), nil
		}

		handler := newPluginsHandler(host, &mockEnablementReader{}, dbMock, nil, testAuthz).withTenantToggleAllowList([]string{"*"})
		r := chi.NewRouter()
		r.Post("/plugins/toggle/{id}", handler.handleToggle)

		req := httptest.NewRequest(http.MethodPost, "/plugins/toggle/feature_plugin", nil)
		req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "test-tenant",
			UserID:   "user-1",
			Role:     "tenant_admin",
		}))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", w.Code, w.Body.String())
		}

		var resp struct {
			Data struct {
				ID      string `json:"id"`
				Enabled bool   `json:"enabled"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}

		if resp.Data.ID != "feature_plugin" || resp.Data.Enabled {
			t.Errorf("expected toggle off (false), got %+v", resp.Data)
		}

		if !strings.Contains(execSql, "UPDATE tenant_modules") {
			t.Errorf("expected UPDATE statement, got: %s", execSql)
		}
		if execArgs[0] != false || execArgs[4] != "tenant-module-uuid-1" {
			t.Errorf("unexpected exec args: %v", execArgs)
		}
		statusPtr, ok := execArgs[2].(*string)
		if !ok || statusPtr == nil || *statusPtr != "cancelled" {
			t.Errorf("expected status cancelled on disable, got: %v", execArgs[2])
		}
		if len(auditArgs) < 7 || auditArgs[1] != "test-tenant" || auditArgs[4] != "feature_plugin" || auditArgs[6] != "disable" {
			t.Errorf("audit entry of the switch: %v", auditArgs)
		}
	})

	t.Run("Toggle with payload override", func(t *testing.T) {
		dbMock := &mockPool{}
		dbMock.queryRowFunc = func(ctx context.Context, sql string, args ...any) pgx.Row {
			if strings.Contains(sql, "SELECT id FROM modules") {
				return mockRow{
					scanFunc: func(dest ...any) error {
						idPtr := dest[0].(*string)
						*idPtr = "module-uuid-1"
						return nil
					},
				}
			}
			if strings.Contains(sql, "SELECT id, enabled FROM tenant_modules") {
				return mockRow{
					scanFunc: func(dest ...any) error {
						idPtr := dest[0].(*string)
						enabledPtr := dest[1].(*bool)
						*idPtr = "tenant-module-uuid-1"
						*enabledPtr = false
						return nil
					},
				}
			}
			return mockRow{}
		}

		var execArgs []any
		dbMock.execFunc = func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			if strings.Contains(sql, "pg_notify") {
				return pgconn.NewCommandTag("SELECT 1"), nil
			}
			if !strings.Contains(sql, "INSERT INTO audit_logs") {
				execArgs = args
			}
			return pgconn.NewCommandTag("UPDATE 1"), nil
		}

		handler := newPluginsHandler(host, &mockEnablementReader{}, dbMock, nil, testAuthz).withTenantToggleAllowList([]string{"*"})
		r := chi.NewRouter()
		r.Post("/plugins/toggle/{id}", handler.handleToggle)

		// Overriding to enabled = true (even though old was false)
		body := `{"enabled": true}`
		req := httptest.NewRequest(http.MethodPost, "/plugins/toggle/feature_plugin", bytes.NewReader([]byte(body)))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "test-tenant",
			UserID:   "user-1",
			Role:     "tenant_admin",
		}))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", w.Code, w.Body.String())
		}

		var resp struct {
			Data struct {
				Enabled bool `json:"enabled"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if !resp.Data.Enabled {
			t.Errorf("expected explicit payload to force enabled=true")
		}
		if execArgs[0] != true {
			t.Errorf("expected update to set true, got: %v", execArgs[0])
		}
	})
}

func TestPluginsHandler_ListSurfaceFilter(t *testing.T) {
	manifests := []pluginkit.Manifest{
		{ID: "crm", Title: "CRM", Version: "1.0.0", Core: false, EnabledByDefault: true},
		{ID: "webhooks", Title: "Webhooks", Version: "1.0.0", Core: false, EnabledByDefault: false},
	}
	host, err := pluginkit.NewHost(manifests)
	if err != nil {
		t.Fatalf("new host: %v", err)
	}
	handler := newPluginsHandler(host, &mockEnablementReader{}, &mockPool{}, nil, testAuthz)
	r := chi.NewRouter()
	r.Get("/plugins", handler.handleList)

	req := httptest.NewRequest(http.MethodGet, "/plugins?surface=tenant", nil)
	req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", Role: "tenant_admin"}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	var resp struct {
		Data struct {
			Plugins []struct {
				ID string `json:"id"`
			} `json:"plugins"`
			Order []string `json:"order"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Data.Plugins) != 1 || resp.Data.Plugins[0].ID != "crm" {
		t.Fatalf("tenant surface filter: got %+v", resp.Data.Plugins)
	}
	if len(resp.Data.Order) != 1 || resp.Data.Order[0] != "crm" {
		t.Fatalf("tenant surface order filter: got %+v", resp.Data.Order)
	}
}

func TestPluginsHandler_ToggleMissingTenantContext(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{ID: "feature_plugin", Title: "Feature Plugin", Version: "1.0.0"},
	})
	if err != nil {
		t.Fatalf("new host: %v", err)
	}

	handler := newPluginsHandler(host, &mockEnablementReader{}, &mockPool{
		queryRowFunc: func(context.Context, string, ...any) pgx.Row {
			t.Fatal("database should not be hit when tenant context is missing")
			return mockRow{}
		},
	}, nil, testAuthz)
	r := chi.NewRouter()
	r.Post("/plugins/toggle/{id}", handler.handleToggle)

	req := httptest.NewRequest(http.MethodPost, "/plugins/toggle/feature_plugin", nil)
	req = req.WithContext(context.Background())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d: %s", w.Code, w.Body.String())
	}
}

func TestPluginsHandler_ToggleNonAdminDeniedBeforeDB(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{ID: "feature_plugin", Title: "Feature Plugin", Version: "1.0.0"},
	})
	if err != nil {
		t.Fatalf("new host: %v", err)
	}

	handler := newPluginsHandler(host, &mockEnablementReader{}, &mockPool{
		queryRowFunc: func(context.Context, string, ...any) pgx.Row {
			t.Fatal("database should not be hit for non-admin caller")
			return mockRow{}
		},
	}, nil, testAuthz)
	r := chi.NewRouter()
	r.Post("/plugins/toggle/{id}", handler.handleToggle)

	req := httptest.NewRequest(http.MethodPost, "/plugins/toggle/feature_plugin", nil)
	req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "test-tenant",
		UserID:   "user-1",
		Role:     "cashier",
	}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden, got %d: %s", w.Code, w.Body.String())
	}
}

func TestPluginsHandler_ToggleModuleRowMissingReturnsNotFound(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{ID: "feature_plugin", Title: "Feature Plugin", Version: "1.0.0"},
	})
	if err != nil {
		t.Fatalf("new host: %v", err)
	}

	handler := newPluginsHandler(host, &mockEnablementReader{}, &mockPool{
		queryRowFunc: func(ctx context.Context, sql string, args ...any) pgx.Row {
			if strings.Contains(sql, "SELECT id FROM modules") {
				return mockRow{
					scanFunc: func(dest ...any) error {
						return pgx.ErrNoRows
					},
				}
			}
			t.Fatalf("unexpected query: %s", sql)
			return mockRow{}
		},
	}, nil, testAuthz)
	r := chi.NewRouter()
	r.Post("/plugins/toggle/{id}", handler.handleToggle)

	req := httptest.NewRequest(http.MethodPost, "/plugins/toggle/feature_plugin", nil)
	req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "test-tenant",
		UserID:   "user-1",
		Role:     "tenant_admin",
	}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found, got %d: %s", w.Code, w.Body.String())
	}
}

func TestPluginGatingMiddleware(t *testing.T) {
	manifests := []pluginkit.Manifest{
		{
			ID:               "feature_plugin",
			Title:            "Feature Plugin",
			Version:          "1.0.0",
			Core:             false,
			EnabledByDefault: false,
			Routes:           []string{"/feature"},
		},
	}
	host, err := pluginkit.NewHost(manifests)
	if err != nil {
		t.Fatalf("new host: %v", err)
	}

	reader := &mockEnablementReader{
		enabledPluginsFunc: func(ctx context.Context, tenantID string) (map[string]bool, error) {
			if tenantID == "tenant-enabled" {
				return map[string]bool{"feature_plugin": true}, nil
			}
			return map[string]bool{"feature_plugin": false}, nil
		},
	}

	middleware := PluginGatingMiddleware(host, reader)
	r := chi.NewRouter()
	r.Use(middleware)
	r.Get("/feature/action", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	r.Get("/unrestricted", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	t.Run("Non-gated route allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/unrestricted", nil)
		req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "tenant-disabled",
		}))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
	})

	t.Run("Gated route denied when plugin is disabled", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/feature/action", nil)
		req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "tenant-disabled",
		}))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden, got %d", w.Code)
		}
	})

	t.Run("Gated route allowed when plugin is enabled", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/feature/action", nil)
		req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "tenant-enabled",
		}))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", w.Code)
		}
	})
}

func TestStripAPIPrefix(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"/api/v1/pos/init", "/pos/init"},
		{"/api/v10/pos/init", "/api/v10/pos/init"},
		{"/pos/init", "/pos/init"},
	}
	for _, tc := range cases {
		if got := StripAPIPrefix(tc.in); got != tc.want {
			t.Errorf("StripAPIPrefix(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBootstrapPlugins_DatabaseSync(t *testing.T) {
	dbMock := &mockPool{}

	var upserted []string
	dbMock.execFunc = func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
		// args: $1=uuid, $2=code, $3=name
		if strings.Contains(sql, "ON CONFLICT") && len(args) >= 2 {
			upserted = append(upserted, args[1].(string))
		}
		return pgconn.NewCommandTag("INSERT 1"), nil
	}

	_, _, err := bootstrapPlugins(context.Background(), dbMock)
	if err != nil {
		t.Fatalf("bootstrapPlugins: %v", err)
	}

	if len(upserted) == 0 {
		t.Fatalf("expected upserts to be executed for registered plugins")
	}
}

type sliceRows struct {
	rows [][]any
	i    int
}

func (r *sliceRows) Close()                                       {}
func (r *sliceRows) Err() error                                   { return nil }
func (r *sliceRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *sliceRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *sliceRows) Next() bool {
	if r.i >= len(r.rows) {
		return false
	}
	r.i++
	return true
}
func (r *sliceRows) Scan(dest ...any) error {
	row := r.rows[r.i-1]
	for i := range dest {
		switch d := dest[i].(type) {
		case *string:
			*d = row[i].(string)
		case *bool:
			*d = row[i].(bool)
		default:
			return errors.New("unsupported scan dest")
		}
	}
	return nil
}
func (r *sliceRows) Values() ([]any, error) { return nil, nil }
func (r *sliceRows) RawValues() [][]byte    { return nil }
func (r *sliceRows) Conn() *pgx.Conn        { return nil }
func (r *sliceRows) TypeMap() *pgtype.Map   { return pgtype.NewMap() }

func TestPluginsHandler_ToggleDisableConflict409(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{
		{ID: "alpha", Title: "Alpha", Version: "1.0.0", Provides: []pluginkit.Capability{"inventory.stock"}, EnabledByDefault: true},
		{ID: "pos_addon", Title: "POS add-on", Version: "1.0.0", Requires: []pluginkit.Capability{"inventory.stock"}, EnabledByDefault: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	dbMock := &mockPool{}
	dbMock.queryRowFunc = func(ctx context.Context, sql string, args ...any) pgx.Row {
		if strings.Contains(sql, "SELECT id FROM modules") {
			return mockRow{scanFunc: func(dest ...any) error {
				*dest[0].(*string) = "module-uuid-inv"
				return nil
			}}
		}
		if strings.Contains(sql, "SELECT id, enabled FROM tenant_modules") {
			return mockRow{scanFunc: func(dest ...any) error {
				*dest[0].(*string) = "tm-inv"
				*dest[1].(*bool) = true
				return nil
			}}
		}
		return mockRow{}
	}
	dbMock.queryFunc = func(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
		if strings.Contains(sql, "FROM tenant_modules") {
			return &sliceRows{rows: [][]any{
				{"alpha", true, true},
				{"pos_addon", true, true},
			}}, nil
		}
		return nil, nil
	}
	handler := newPluginsHandler(host, &mockEnablementReader{}, dbMock, nil, testAuthz).withTenantToggleAllowList([]string{"*"})
	r := chi.NewRouter()
	r.Post("/plugins/toggle/{id}", handler.handleToggle)
	body := bytes.NewBufferString(`{"enabled":false}`)
	req := httptest.NewRequest(http.MethodPost, "/plugins/toggle/alpha", body)
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "test-tenant", UserID: "user-1", Role: "tenant_admin",
	}))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict, got %d: %s", w.Code, w.Body.String())
	}
}
