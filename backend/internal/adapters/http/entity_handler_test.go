package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// testPlatformAuthPort delegates RBAC to platformauth so entity-handler tests keep
// exercising real role/permission matrices without production DI.
type testPlatformAuthPort struct{}

type entityEnablementReader map[string]bool

func (r entityEnablementReader) EnabledPlugins(context.Context, string) (map[string]bool, error) {
	return r, nil
}

func (entityEnablementReader) CompanyEnabledPlugins(context.Context, string, string) (map[string]bool, error) {
	return nil, nil
}

func (testPlatformAuthPort) Authorize(ctx context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	if err := (testPlatformAuthPort{}).CheckPermission(ctx, req.Resource, req.Action); err != nil {
		return plugincaps.AuthorizeResult{Allowed: false, Reason: err.Error()}
	}
	return plugincaps.AuthorizeResult{Allowed: true}
}

func (testPlatformAuthPort) CheckPermission(ctx context.Context, resource, action string) error {
	normalized := platformauth.NormalizeAction(action)
	if normalized == "" {
		normalized = plugincaps.ActionView
	}
	return platformauth.CheckPermission(ctx, resource, normalized)
}

func (testPlatformAuthPort) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	normalized := platformauth.NormalizeAction(action)
	if normalized == "" {
		normalized = plugincaps.ActionView
	}
	limits, err := platformauth.CheckPermissionWithLimits(ctx, resource, normalized)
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

func (testPlatformAuthPort) GetPermissions(context.Context, string, string) ([]string, error) {
	return nil, nil
}

func (testPlatformAuthPort) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	return platformauth.PassesDataScope(ctx, entity, item)
}

func (testPlatformAuthPort) StripUnpermittedFields(
	ctx context.Context,
	entity string,
	data map[string]any,
	action string,
) map[string]any {
	return platformauth.StripUnpermittedFields(ctx, entity, data, platformauth.Action(action))
}

func (testPlatformAuthPort) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return platformauth.StripReadRestrictedFields(ctx, entity, item)
}

func (testPlatformAuthPort) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return platformauth.ApplyDataScopeToFilters(ctx, entity, filters)
}

// entityHandlerWithAdminScope wraps the entity routes with scope and claims so permission checks pass in tests.
func entityHandlerWithAdminScope(repo repository.EntityRepository) http.Handler {
	h := NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).Routes()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.Scope{TenantID: "test-tenant", CompanyID: "test-company", UserID: "test-user", Role: "admin"}
		ctx := tenant.WithScope(r.Context(), scope)
		ctx = platformhttp.WithClaimsForTest(
			ctx,
			&platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role},
		)
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

func entityHandlerWithTenantOnlyScope(repo repository.EntityRepository) http.Handler {
	h := NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).Routes()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.Scope{TenantID: "test-tenant", UserID: "test-user", Role: "admin"}
		ctx := tenant.WithScope(r.Context(), scope)
		ctx = platformhttp.WithClaimsForTest(
			ctx,
			&platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role},
		)
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

func entityPermissionRequest(role string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/entities/test", nil)
	scope := tenant.Scope{TenantID: "test-tenant", CompanyID: "test-company", UserID: "test-user", Role: role}
	ctx := tenant.WithScope(req.Context(), scope)
	ctx = platformhttp.WithClaimsForTest(
		ctx,
		&platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, CompanyID: scope.CompanyID, Role: scope.Role},
	)
	return req.WithContext(ctx)
}

func TestEntityHandler_CreateGetListUpdateDelete(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	// Create
	createResp := doEntityPost(t, handler, "/Product/", map[string]any{
		"id": "ep-1", "name": "Entity Product",
	})
	if createResp.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d (body=%s)", createResp.Code, createResp.Body.String())
	}

	// Get
	getResp := doEntityGet(t, handler, "/Product/ep-1")
	if getResp.Code != http.StatusOK {
		t.Fatalf("get: expected 200, got %d", getResp.Code)
	}
	getData := decodeEntityData(t, getResp)
	if getData["id"] != "ep-1" {
		t.Fatalf("get: expected id ep-1, got %v", getData["id"])
	}

	// List
	listResp := doEntityPost(t, handler, "/Product/list", nil)
	if listResp.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d", listResp.Code)
	}

	// Filter
	filterResp := doEntityPost(t, handler, "/Product/filter", map[string]any{
		"filters": map[string]any{},
		"page":    1,
		"size":    10,
	})
	if filterResp.Code != http.StatusOK {
		t.Fatalf("filter: expected 200, got %d", filterResp.Code)
	}

	// Update
	updateResp := doEntityPatch(t, handler, "/Product/ep-1", map[string]any{
		"name": "Updated Entity Product",
	})
	if updateResp.Code != http.StatusOK {
		t.Fatalf("update: expected 200, got %d", updateResp.Code)
	}

	// Delete
	deleteResp := doEntityDelete(t, handler, "/Product/ep-1")
	if deleteResp.Code != http.StatusOK {
		t.Fatalf("delete: expected 200, got %d", deleteResp.Code)
	}
}

func TestEntityHandler_PluginGateTagsEntityOwnerModuleContext(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{{
		ID:      "catalog",
		Version: "1.0.0",
		Title:   "Catalog",
		Core:    true,
		Entities: []pluginkit.Entity{{
			Name:  "Product",
			Table: "products",
		}},
	}})
	if err != nil {
		t.Fatalf("NewHost: %v", err)
	}

	h := &EntityHandler{pluginHost: host, auth: testPlatformAuthPort{}}
	next := h.pluginGate(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if got := logging.ModuleFromContext(r.Context()); got != "catalog" {
			t.Fatalf("module context = %q, want catalog", got)
		}
	}))

	req := httptest.NewRequest(http.MethodGet, "/Product", nil)
	req = withEntityRouteParam(req, "Product")
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{
		TenantID:  "test-tenant",
		CompanyID: "test-company",
		UserID:    "test-user",
		Role:      "admin",
	}))
	next.ServeHTTP(httptest.NewRecorder(), req)
}

func TestEntityHandler_PluginGateUsesPluginNotEnabledErrorCode(t *testing.T) {
	host, err := pluginkit.NewHost([]pluginkit.Manifest{{
		ID:      "events",
		Version: "1.0.0",
		Title:   "Events",
		Entities: []pluginkit.Entity{{
			Name:  "Event",
			Table: "events",
		}},
	}})
	if err != nil {
		t.Fatalf("NewHost: %v", err)
	}

	h := &EntityHandler{
		pluginHost: host,
		enabled:    entityEnablementReader{"events": false},
		auth:       testPlatformAuthPort{},
	}
	called := false
	next := h.pluginGate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	req := withEntityRouteParam(httptest.NewRequest(http.MethodPost, "/Event/filter", nil), "Event")
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "manager-1",
		Role:      "manager",
	}))
	recorder := httptest.NewRecorder()
	next.ServeHTTP(recorder, req)

	if called {
		t.Fatal("disabled plugin request reached the entity handler")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
	var response platformhttp.ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Error.ErrorCode != apperr.ErrCodePluginNotEnabled {
		t.Fatalf("error_code = %d, want %d", response.Error.ErrorCode, apperr.ErrCodePluginNotEnabled)
	}
}

func withEntityRouteParam(req *http.Request, entity string) *http.Request {
	routeCtx := chi.NewRouteContext()
	routeCtx.URLParams.Add("entityName", entity)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeCtx))
}

// Staff file and edit their own expense claims (the data scope limits them to
// their own rows); deciding claims (expense:approve) stays with finance.
func TestEntityHandler_CheckPermission_ExpenseClaims(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	h := &EntityHandler{auth: testPlatformAuthPort{}}
	if !h.checkPermission(entityPermissionRequest("accountant"), "Expense", plugincaps.ActionApprove) {
		t.Fatal("accountant should approve expenses")
	}
	if !h.checkPermission(entityPermissionRequest("sales_rep"), "Expense", plugincaps.ActionEdit) {
		t.Fatal("sales rep should edit their own expense claims")
	}
	if h.checkPermission(entityPermissionRequest("sales_rep"), "Expense", plugincaps.ActionApprove) {
		t.Fatal("sales rep must not approve expenses")
	}
	// The till pays petty cash as a cash movement; a cashier files no claims.
	if h.checkPermission(entityPermissionRequest("cashier"), "Expense", plugincaps.ActionCreate) {
		t.Fatal("cashier must not create expenses")
	}
}

// The entity API matches what each role's pages offer: a cashier sells at the
// till but issues no quotations or invoices; a manager keeps suppliers and
// quotations.
func TestEntityHandler_CheckPermission_ShopRoleDocuments(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	h := &EntityHandler{auth: testPlatformAuthPort{}}
	for _, entity := range []string{"Quotation", "Invoice"} {
		if h.checkPermission(entityPermissionRequest("cashier"), entity, plugincaps.ActionCreate) {
			t.Fatalf("cashier must not create %s", entity)
		}
	}
	for _, entity := range []string{"Vendor", "Quotation", "PurchaseOrder"} {
		if !h.checkPermission(entityPermissionRequest("manager"), entity, plugincaps.ActionCreate) {
			t.Fatalf("manager should create %s", entity)
		}
	}
	if !h.checkPermission(entityPermissionRequest("viewer"), "PurchaseOrder", plugincaps.ActionView) ||
		h.checkPermission(entityPermissionRequest("viewer"), "PurchaseOrder", plugincaps.ActionCreate) {
		t.Fatal("viewer reads purchase orders and creates none")
	}
}

func TestEntityHandler_CheckPermission_UsesPOSResourceAliasesWithoutScaffoldFallback(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	h := &EntityHandler{auth: testPlatformAuthPort{}}
	req := entityPermissionRequest("manager")

	if !h.checkPermission(req, "PosTerminalConfig", plugincaps.ActionView) {
		t.Fatal("manager should have PosTerminalConfig view via posconfiguration alias")
	}
	if h.checkPermission(req, "PosTerminalConfig", plugincaps.ActionEdit) {
		t.Fatal("manager PosTerminalConfig access must remain view-only")
	}
	if !h.checkPermission(req, "ReceiptTemplate", plugincaps.ActionView) {
		t.Fatal("manager should have ReceiptTemplate view access")
	}
	if h.checkPermission(req, "ReceiptTemplate", plugincaps.ActionEdit) {
		t.Fatal("manager ReceiptTemplate access must remain view-only")
	}
}

func TestEntityHandler_CheckPermission_SaleLedgerUsesPOSGrant(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	h := &EntityHandler{auth: testPlatformAuthPort{}}

	for _, role := range []string{"cashier", "inventory_manager", "viewer"} {
		if !h.checkPermission(entityPermissionRequest(role), "Sale", plugincaps.ActionView) {
			t.Fatalf("%s should view Sale through the POS grant", role)
		}
	}
}

func TestEntityHandler_CheckPermission_PayrollRunUsesPayrollRunsGrant(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	h := &EntityHandler{auth: testPlatformAuthPort{}}
	req := entityPermissionRequest("manager")
	if !h.checkPermission(req, "PayrollRun", plugincaps.ActionView) {
		t.Fatal("manager should view PayrollRun via payroll_runs grant")
	}
}

func TestEntityHandler_CheckPermission_PayslipUsesPayslipsGrant(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	h := &EntityHandler{auth: testPlatformAuthPort{}}
	req := entityPermissionRequest("manager")
	if !h.checkPermission(req, "Payslip", plugincaps.ActionView) {
		t.Fatal("manager should view Payslip via payslips grant")
	}
}

func TestEntityHandler_CheckPermission_AuditLogUsesAuditLogsGrant(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	h := &EntityHandler{auth: testPlatformAuthPort{}}
	req := entityPermissionRequest("manager")
	if !h.checkPermission(req, "AuditLog", plugincaps.ActionView) {
		t.Fatal("manager should filter AuditLog via audit_logs view grant")
	}
}

func TestEntityHandler_BulkCreate(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	resp := doEntityPost(t, handler, "/Product/bulk-create", map[string]any{
		"items": []map[string]any{
			{"id": "bc-1", "name": "Bulk 1"},
			{"id": "bc-2", "name": "Bulk 2"},
		},
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("bulk-create: expected 200, got %d", resp.Code)
	}
}

func TestEntityHandler_BulkDelete(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	createResp := doEntityPost(t, handler, "/Product/bulk-create", map[string]any{
		"items": []map[string]any{
			{"id": "bd-1", "name": "Del 1"},
			{"id": "bd-2", "name": "Del 2"},
		},
	})
	if createResp.Code != http.StatusOK {
		t.Fatalf("bulk-create seed: expected 200, got %d (body=%s)", createResp.Code, createResp.Body.String())
	}

	resp := doEntityPost(t, handler, "/Product/bulk-delete", map[string]any{
		"ids": []string{"bd-1", "bd-2"},
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("bulk-delete: expected 200, got %d (body=%s)", resp.Code, resp.Body.String())
	}
}

func TestEntityHandler_BulkDelete_RequiresCompanyScope(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "bdc-1", "name": "Del 1"})
	handler := entityHandlerWithTenantOnlyScope(repo)

	resp := doEntityPost(t, handler, "/Product/bulk-delete", map[string]any{
		"ids": []string{"bdc-1"},
	})
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("bulk-delete without company scope: expected 400, got %d (body=%s)", resp.Code, resp.Body.String())
	}
}

func TestEntityHandler_Create_RequiresCompanyScope(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithTenantOnlyScope(repo)

	resp := doEntityPost(t, handler, "/Product/", map[string]any{
		"id": "missing-company-1", "name": "No Company",
	})
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("create without company scope: expected 400, got %d (body=%s)", resp.Code, resp.Body.String())
	}
}

func TestEntityHandler_Delete_RequiresCompanyScope(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "Product", map[string]any{
		"id": "missing-company-delete-1", "name": "No Company Delete",
	})
	handler := entityHandlerWithTenantOnlyScope(repo)

	resp := doEntityDelete(t, handler, "/Product/missing-company-delete-1")
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("delete without company scope: expected 400, got %d (body=%s)", resp.Code, resp.Body.String())
	}
}

func TestEntityHandler_ReadEndpoints_RequireCompanyScope(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "p-read-1", "name": "Read Scope"})
	handler := entityHandlerWithTenantOnlyScope(repo)

	listResp := doEntityPost(t, handler, "/Product/list", nil)
	if listResp.Code != http.StatusBadRequest {
		t.Fatalf("list without company scope: expected 400, got %d (body=%s)", listResp.Code, listResp.Body.String())
	}

	filterResp := doEntityPost(t, handler, "/Product/filter", map[string]any{"filters": map[string]any{}})
	if filterResp.Code != http.StatusBadRequest {
		t.Fatalf(
			"filter without company scope: expected 400, got %d (body=%s)",
			filterResp.Code,
			filterResp.Body.String(),
		)
	}

	searchResp := doEntityPost(t, handler, "/Product/search", map[string]any{"q": "read"})
	if searchResp.Code != http.StatusBadRequest {
		t.Fatalf(
			"search without company scope: expected 400, got %d (body=%s)",
			searchResp.Code,
			searchResp.Body.String(),
		)
	}

	getResp := doEntityGet(t, handler, "/Product/p-read-1")
	if getResp.Code != http.StatusBadRequest {
		t.Fatalf("get without company scope: expected 400, got %d (body=%s)", getResp.Code, getResp.Body.String())
	}
}

func TestEntityHandler_ReadScope_AllowsCompanyEntityWithoutCompanyContext(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "Company", map[string]any{"id": "cmp-1", "name": "Company 1"})
	handler := entityHandlerWithTenantOnlyScope(repo)

	resp := doEntityPost(t, handler, "/Company/list", nil)
	if resp.Code != http.StatusOK {
		t.Fatalf("list company with tenant-only scope: expected 200, got %d (body=%s)", resp.Code, resp.Body.String())
	}
}

func TestEntityHandler_UserRoleFilter_allowsAuthUserAndActive(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "UserRole", map[string]any{
		"id":           "7e7b15ff-0167-5b1b-9a40-6be6b44c8cba1",
		"auth_user_id": "u1",
		"is_active":    true,
		"tenant_id":    "test-tenant",
		"role_type":    "tenant_admin",
	})
	handler := entityHandlerWithTenantOnlyScope(repo)

	resp := doEntityPost(t, handler, "/UserRole/filter", map[string]any{
		"filters": map[string]any{
			"auth_user_id": "u1",
			"is_active":    true,
		},
		"page": 1,
		"size": 10,
	})
	if resp.Code != http.StatusOK {
		t.Fatalf(
			"UserRole filter with auth_user_id/is_active: expected 200, got %d (body=%s)",
			resp.Code,
			resp.Body.String(),
		)
	}
}

func TestEntityHandler_UserRoleFilter_allowsFieldsProjection(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "UserRole", map[string]any{
		"id":           "7e7b15ff-0167-5b1b-9a40-6be6b44c8cba1",
		"auth_user_id": "u1",
		"is_active":    true,
		"tenant_id":    "test-tenant",
		"role_type":    "tenant_admin",
	})
	handler := entityHandlerWithTenantOnlyScope(repo)

	resp := doEntityPost(t, handler, "/UserRole/filter", map[string]any{
		"filters": map[string]any{
			"auth_user_id": "u1",
			"is_active":    true,
		},
		"fields": []string{"auth_user_id", "role_type"},
		"page":   1,
		"size":   10,
	})
	if resp.Code != http.StatusOK {
		t.Fatalf(
			"UserRole filter with fields projection: expected 200, got %d (body=%s)",
			resp.Code,
			resp.Body.String(),
		)
	}
}

func TestEntityHandler_NotificationFilter_allowsAuthUserId(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	resp := doEntityPost(t, handler, "/Notification/filter", map[string]any{
		"filters": map[string]any{"auth_user_id": "u1"},
		"sort":    "-created_at",
		"page":    1,
		"size":    10,
	})
	if resp.Code != http.StatusOK {
		t.Fatalf(
			"Notification filter with auth_user_id: expected 200, got %d (body=%s)",
			resp.Code,
			resp.Body.String(),
		)
	}
}

func TestEntityHandler_NotificationFilter_allowsTypeDedupFields(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	resp := doEntityPost(t, handler, "/Notification/filter", map[string]any{
		"filters": map[string]any{
			"auth_user_id": "u1",
			"type":         "stock_alert",
			"entity_type":  "Product",
			"entity_id":    "bulk",
			"is_read":      false,
		},
		"sort": "-created_at",
		"page": 1,
		"size": 10,
	})
	if resp.Code != http.StatusOK {
		t.Fatalf(
			"Notification filter with type dedup fields: expected 200, got %d (body=%s)",
			resp.Code,
			resp.Body.String(),
		)
	}
}

func TestEntityHandler_ModuleFilter_allowsCodeAndIsActive(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithTenantOnlyScope(repo)

	resp := doEntityPost(t, handler, "/Module/filter", map[string]any{
		"filters": map[string]any{"code": "sales", "is_active": true},
		"sort":    "display_order",
		"page":    1,
		"size":    10,
	})
	if resp.Code != http.StatusOK {
		t.Fatalf(
			"Module filter with code/is_active: expected 200, got %d (body=%s)",
			resp.Code,
			resp.Body.String(),
		)
	}
}

func TestEntityHandler_CompanySettingsFilter_allowsKey(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	resp := doEntityPost(t, handler, "/CompanySettings/filter", map[string]any{
		"filters": map[string]any{"key": "feature_flags"},
		"page":    1,
		"size":    10,
	})
	if resp.Code != http.StatusOK {
		t.Fatalf(
			"CompanySettings filter with key: expected 200, got %d (body=%s)",
			resp.Code,
			resp.Body.String(),
		)
	}
}

func TestDecodeJSONStrict_RejectsTrailingTokens(t *testing.T) {
	handler := entityHandlerWithAdminScope(newMockRepo())
	raw := []byte(`{"items":[{"id":"b1"}]} {"extra":true}`)
	req := httptest.NewRequest(http.MethodPost, "/Product/bulk-create", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bulk-create trailing tokens: expected 400, got %d (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestEntityHandler_Schema(t *testing.T) {
	h := NewEntityHandler(crud.NewCRUDPort(newMockRepo()), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).Routes()
	get := func(role string) int {
		req := httptest.NewRequest(http.MethodGet, "/Product/schema", nil)
		req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "test-tenant", CompanyID: "test-company", UserID: "u1", Role: role}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := get("admin"); code != http.StatusForbidden {
		t.Fatalf("tenant admin: expected 403, got %d", code)
	}
	if code := get("platform_admin"); code != http.StatusOK {
		t.Fatalf("platform admin: expected 200, got %d", code)
	}
}

func TestEntityHandler_ViewerCannotCreate(t *testing.T) {
	repo := newMockRepo()
	h := NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).Routes()
	scope := tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "viewer"}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := tenant.WithScope(r.Context(), scope)
		ctx = platformhttp.WithClaimsForTest(
			ctx,
			&platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role},
		)
		h.ServeHTTP(w, r.WithContext(ctx))
	})

	resp := doEntityPost(t, handler, "/Product/", map[string]any{"id": "p1", "name": "Test"})
	if resp.Code != http.StatusForbidden {
		t.Fatalf("viewer create: expected 403, got %d (body=%s)", resp.Code, resp.Body.String())
	}
}

func TestEntityHandler_ViewerCanList(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "v1", "name": "Viewable"})
	h := NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).Routes()
	scope := tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "viewer"}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := tenant.WithScope(r.Context(), scope)
		ctx = platformhttp.WithClaimsForTest(
			ctx,
			&platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role},
		)
		h.ServeHTTP(w, r.WithContext(ctx))
	})

	resp := doEntityPost(t, handler, "/Product/list", nil)
	if resp.Code != http.StatusOK {
		t.Fatalf("viewer list: expected 200, got %d (body=%s)", resp.Code, resp.Body.String())
	}
}

func TestEntityHandler_InvalidEntityName_ReturnsBadRequest(t *testing.T) {
	handler := entityHandlerWithAdminScope(newMockRepo())
	// Entity name too long
	longName := ""
	for i := 0; i < 150; i++ {
		longName += "a"
	}
	resp := doEntityGet(t, handler, "/"+longName+"/schema")
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("long entity name: expected 400, got %d", resp.Code)
	}
}

func TestEntityHandler_NewEntities(t *testing.T) {
	entities := []string{
		"StockTransfer", "StockCount", "Batch",
		"Quotation", "Expense", "Budget",
		"Project", "Coupon",
	}
	for _, entity := range entities {
		state := entitypolicy.EntitySupportStateInternal(entity)
		if state != entitypolicy.SupportImplemented {
			t.Errorf("expected %q to be implemented, got %s", entity, state)
		}
	}
}

func TestEntityHandler_Search_WithPageAndSize(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "sp-1", "name": "Search One"})
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "sp-2", "name": "Search Two"})
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "sp-3", "name": "Search Three"})
	handler := entityHandlerWithAdminScope(repo)

	resp := doEntityPost(t, handler, "/Product/search", map[string]any{
		"q":    "search",
		"page": 2,
		"size": 1,
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("search paged: expected 200, got %d (body=%s)", resp.Code, resp.Body.String())
	}

	var decoded map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode search response: %v", err)
	}
	data, _ := decoded["data"].(map[string]any)
	if data == nil {
		t.Fatalf("missing data envelope: %s", resp.Body.String())
	}
	items, _ := data["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected exactly one item on page 2 size 1, got %d", len(items))
	}
	if gotPage, _ := data["page"].(float64); int(gotPage) != 2 {
		t.Fatalf("expected page=2, got %v", data["page"])
	}
	if gotSize, _ := data["size"].(float64); int(gotSize) != 1 {
		t.Fatalf("expected size=1, got %v", data["size"])
	}
	if gotTotal, _ := data["total"].(float64); int(gotTotal) < 2 {
		t.Fatalf("expected total >= 2, got %v", data["total"])
	}
}

func TestEntityHandler_Filter_GroupedSearch_PaginatesByGroups(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "g-1", "name": "Milk A", "category_id": "cat-a"})
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "g-2", "name": "Milk B", "category_id": "cat-a"})
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "g-3", "name": "Milk C", "category_id": "cat-b"})
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "g-4", "name": "Bread", "category_id": "cat-c"})

	resp := doEntityPost(t, handler, "/Product/filter", map[string]any{
		"filters":       map[string]any{},
		"q":             "milk",
		"search_fields": []string{"name"},
		"group_by":      "category_id",
		"group_buckets": true,
		"response_mode": "paginated",
		"count_mode":    "exact",
		"page":          1,
		"size":          1,
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("grouped search: expected 200, got %d (body=%s)", resp.Code, resp.Body.String())
	}

	var decoded map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode grouped search response: %v", err)
	}
	data, _ := decoded["data"].(map[string]any)
	if data == nil {
		t.Fatalf("missing data envelope: %s", resp.Body.String())
	}
	if gotGroupBy, _ := data["group_by"].(string); gotGroupBy != "category_id" {
		t.Fatalf("expected group_by=category_id, got %v", data["group_by"])
	}
	if gotTotal, _ := data["total"].(float64); int(gotTotal) != 3 {
		t.Fatalf("expected total rows=3, got %v", data["total"])
	}
	if gotGroups, _ := data["total_groups"].(float64); int(gotGroups) != 2 {
		t.Fatalf("expected total_groups=2, got %v", data["total_groups"])
	}
	groupOrder, _ := data["group_order"].([]any)
	if len(groupOrder) != 1 {
		t.Fatalf("expected one group on page 1, got %d", len(groupOrder))
	}
	groups, _ := data["groups"].(map[string]any)
	if len(groups) != 1 {
		t.Fatalf("expected one visible group payload, got %d", len(groups))
	}

	respPageTwo := doEntityPost(t, handler, "/Product/filter", map[string]any{
		"filters":       map[string]any{},
		"q":             "milk",
		"search_fields": []string{"name"},
		"group_by":      "category_id",
		"group_buckets": true,
		"response_mode": "paginated",
		"count_mode":    "exact",
		"page":          2,
		"size":          1,
	})
	if respPageTwo.Code != http.StatusOK {
		t.Fatalf("grouped search page 2: expected 200, got %d (body=%s)", respPageTwo.Code, respPageTwo.Body.String())
	}
	var pageTwoDecoded map[string]any
	if err := json.Unmarshal(respPageTwo.Body.Bytes(), &pageTwoDecoded); err != nil {
		t.Fatalf("decode grouped search page 2 response: %v", err)
	}
	pageTwoData, _ := pageTwoDecoded["data"].(map[string]any)
	pageTwoOrder, _ := pageTwoData["group_order"].([]any)
	if len(pageTwoOrder) != 1 {
		t.Fatalf("expected one group on page 2, got %d", len(pageTwoOrder))
	}
	if len(groupOrder) == 1 && len(pageTwoOrder) == 1 && groupOrder[0] == pageTwoOrder[0] {
		t.Fatalf("expected different group keys between page 1 and page 2, both were %v", groupOrder[0])
	}
}

func TestEntityHandler_Filter_GroupedSearch_InvalidGroupBy(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	resp := doEntityPost(t, handler, "/Product/filter", map[string]any{
		"filters":       map[string]any{},
		"group_by":      "bad-field",
		"group_buckets": true,
		"response_mode": "paginated",
		"page":          1,
		"size":          10,
	})
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("invalid group_by: expected 400, got %d (body=%s)", resp.Code, resp.Body.String())
	}
}

func TestEntityHandler_Filter_InvalidSearchFieldIdentifier(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	resp := doEntityPost(t, handler, "/Product/filter", map[string]any{
		"filters":       map[string]any{},
		"q":             "milk",
		"search_fields": []string{"name", "bad-field"},
		"response_mode": "paginated",
		"page":          1,
		"size":          10,
	})
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("invalid search_fields identifier: expected 400, got %d (body=%s)", resp.Code, resp.Body.String())
	}
}

func TestEntityHandler_List_PendingCountMode(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "d1", "name": "Pending One"})
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "d2", "name": "Pending Two"})
	handler := entityHandlerWithAdminScope(repo)

	resp := doEntityPost(t, handler, "/Product/list", map[string]any{
		"page":       1,
		"size":       1,
		"count_mode": "pending",
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("pending list: expected 200, got %d (body=%s)", resp.Code, resp.Body.String())
	}

	var decoded map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode pending list response: %v", err)
	}
	meta, _ := decoded["meta"].(map[string]any)
	if meta == nil {
		t.Fatalf("missing meta envelope: %s", resp.Body.String())
	}
	if meta["total"] != nil {
		t.Fatalf("expected pending total to be null, got %v", meta["total"])
	}
	if pending, _ := meta["total_pending"].(bool); !pending {
		t.Fatalf("expected total_pending=true, got %v", meta["total_pending"])
	}
}

func TestEntityHandler_Filter_CountOnly(t *testing.T) {
	repo := newMockRepo()
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "c1", "name": "Count One"})
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "c2", "name": "Count Two"})
	handler := entityHandlerWithAdminScope(repo)

	resp := doEntityPost(t, handler, "/Product/filter", map[string]any{
		"filters":       map[string]any{},
		"page":          1,
		"size":          10,
		"include_items": false,
		"count_mode":    "exact",
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("count-only filter: expected 200, got %d (body=%s)", resp.Code, resp.Body.String())
	}

	var decoded map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode count-only filter response: %v", err)
	}
	data, _ := decoded["data"].([]any)
	if len(data) != 0 {
		t.Fatalf("expected empty data for count-only filter, got %d rows", len(data))
	}
	meta, _ := decoded["meta"].(map[string]any)
	if meta == nil {
		t.Fatalf("missing meta envelope: %s", resp.Body.String())
	}
	if got, _ := meta["total"].(float64); int(got) != 2 {
		t.Fatalf("expected total=2, got %v", meta["total"])
	}
}

func TestEntityHandler_Filter_EmptyBodyReturnsBadRequest(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	req := httptest.NewRequest(http.MethodPost, "/Product/filter", bytes.NewReader(nil))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty body: expected 400, got %d (body=%s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "empty request body") {
		t.Fatalf("expected empty request body message, got %s", rec.Body.String())
	}
}

func TestEntityHandler_Filter_ClientCanceledBodyReadReturnsEarly(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodPost, "/Product/filter", iotest.ErrReader(context.Canceled)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("client canceled decode should return early, got %d", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("client canceled decode should not write response body, got %s", rec.Body.String())
	}
}

func TestEntityHandler_Filter_SortDescending(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithAdminScope(repo)
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "s-1", "name": "Alpha"})
	_, _ = repo.Create(t.Context(), "Product", map[string]any{"id": "s-2", "name": "Zulu"})

	resp := doEntityPost(t, handler, "/Product/filter", map[string]any{
		"filters": map[string]any{},
		"sort":    "-name",
		"size":    10,
		"page":    1,
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("filter sort desc: expected 200, got %d (body=%s)", resp.Code, resp.Body.String())
	}

	var decoded struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode sort response: %v", err)
	}
	if len(decoded.Data) < 2 {
		t.Fatalf("expected at least two rows, got %d", len(decoded.Data))
	}
	if decoded.Data[0]["name"] != "Zulu" {
		t.Fatalf("expected first row to be Zulu, got %v", decoded.Data[0]["name"])
	}
}

func BenchmarkEntityHandler_List_CountMode(b *testing.B) {
	repo := newMockRepo()
	for i := 0; i < 1000; i++ {
		_, _ = repo.Create(b.Context(), "Product", map[string]any{
			"id":   "bench-" + strconv.Itoa(i),
			"name": "Bench Product",
		})
	}
	handler := entityHandlerWithAdminScope(repo)

	b.Run("exact", func(b *testing.B) {
		b.ReportAllocs()
		body := map[string]any{"page": 1, "size": 50, "count_mode": "exact"}
		for i := 0; i < b.N; i++ {
			rec := doEntityPostB(b, handler, "/Product/list", body)
			if rec.Code != http.StatusOK {
				b.Fatalf("expected 200, got %d", rec.Code)
			}
		}
	})

	b.Run("pending", func(b *testing.B) {
		b.ReportAllocs()
		body := map[string]any{"page": 1, "size": 50, "count_mode": "pending"}
		for i := 0; i < b.N; i++ {
			rec := doEntityPostB(b, handler, "/Product/list", body)
			if rec.Code != http.StatusOK {
				b.Fatalf("expected 200, got %d", rec.Code)
			}
		}
	})
}

func doEntityPostB(b *testing.B, h http.Handler, path string, body any) *httptest.ResponseRecorder {
	b.Helper()
	raw := []byte("{}")
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			b.Fatalf("marshal: %v", err)
		}
		raw = encoded
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func doEntityPost(t *testing.T, h http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
	} else {
		raw = []byte("{}")
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func doEntityGet(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func doEntityPatch(t *testing.T, h http.Handler, path string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPatch, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func doEntityDelete(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodDelete, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeEntityData(t *testing.T, resp *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode: %v (body=%s)", err, resp.Body.String())
	}
	outer, _ := decoded["data"].(map[string]any)
	if outer == nil {
		t.Fatalf("data is nil (body=%s)", resp.Body.String())
	}
	// Entity handler returns {"data": {...}}; nested {"data": {"data": ...}} also supported
	data, _ := outer["data"].(map[string]any)
	if data == nil {
		data = outer
	}
	return data
}

func entityHandlerWithSalesRepScope(repo repository.EntityRepository) http.Handler {
	h := NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).Routes()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.Scope{
			TenantID:  "test-tenant",
			CompanyID: "test-company",
			UserID:    "sales-rep-1",
			Role:      "sales_rep",
		}
		ctx := tenant.WithScope(r.Context(), scope)
		ctx = platformhttp.WithClaimsForTest(
			ctx,
			&platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role},
		)
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

func TestEntityHandler_DataScope_GetOwnSalesOrder(t *testing.T) {
	repo := newMockRepo()
	repo.data["SalesOrder"] = map[string]map[string]any{
		"so-own": {
			"id": "so-own", "created_by": "sales-rep-1", "company_id": "test-company",
		},
		"so-other": {
			"id": "so-other", "created_by": "other-user", "company_id": "test-company",
		},
	}
	handler := entityHandlerWithSalesRepScope(repo)

	ownResp := doEntityGet(t, handler, "/SalesOrder/so-own")
	if ownResp.Code != http.StatusOK {
		t.Fatalf("own get: expected 200, got %d (body=%s)", ownResp.Code, ownResp.Body.String())
	}

	otherResp := doEntityGet(t, handler, "/SalesOrder/so-other")
	if otherResp.Code != http.StatusForbidden {
		t.Fatalf("other get: expected 403, got %d (body=%s)", otherResp.Code, otherResp.Body.String())
	}
}

func TestEntityHandler_RoleList_allowsAccessControlView(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithManagerScope(repo)

	resp := doEntityPost(t, handler, "/Role/list", map[string]any{"page": 1, "size": 10})
	if resp.Code != http.StatusOK {
		t.Fatalf("Role list for manager with access_control scaffold view: expected 200, got %d (body=%s)", resp.Code, resp.Body.String())
	}

	templateResp := doEntityPost(t, handler, "/RoleTemplate/filter", map[string]any{
		"filters": map[string]any{},
		"page":    1,
		"size":    10,
	})
	if templateResp.Code != http.StatusOK {
		t.Fatalf("RoleTemplate filter for manager with access_control scaffold view: expected 200, got %d (body=%s)", templateResp.Code, templateResp.Body.String())
	}

	userResp := doEntityPost(t, handler, "/User/list", map[string]any{"page": 1, "size": 10})
	if userResp.Code != http.StatusOK {
		t.Fatalf("User list for manager with users scaffold view: expected 200, got %d (body=%s)", userResp.Code, userResp.Body.String())
	}

	userRoleResp := doEntityPost(t, handler, "/UserRole/filter", map[string]any{
		"filters": map[string]any{},
		"page":    1,
		"size":    10,
	})
	if userRoleResp.Code != http.StatusOK {
		t.Fatalf("UserRole filter for manager with access_control scaffold view: expected 200, got %d (body=%s)", userRoleResp.Code, userRoleResp.Body.String())
	}

	employeeResp := doEntityPost(t, handler, "/Employee/list", map[string]any{"page": 1, "size": 10})
	if employeeResp.Code != http.StatusOK {
		t.Fatalf("Employee list for manager with employees scaffold view: expected 200, got %d (body=%s)", employeeResp.Code, employeeResp.Body.String())
	}

	departmentResp := doEntityPost(t, handler, "/Department/filter", map[string]any{
		"filters": map[string]any{},
		"page":    1,
		"size":    10,
	})
	if departmentResp.Code != http.StatusOK {
		t.Fatalf("Department filter for manager with departments scaffold view: expected 200, got %d (body=%s)", departmentResp.Code, departmentResp.Body.String())
	}

	vendorResp := doEntityPost(t, handler, "/Vendor/list", map[string]any{"page": 1, "size": 10})
	if vendorResp.Code != http.StatusOK {
		t.Fatalf("Vendor list for manager with vendors scaffold view: expected 200, got %d (body=%s)", vendorResp.Code, vendorResp.Body.String())
	}

	purchaseOrderResp := doEntityPost(t, handler, "/PurchaseOrder/filter", map[string]any{
		"filters": map[string]any{},
		"page":    1,
		"size":    10,
	})
	if purchaseOrderResp.Code != http.StatusOK {
		t.Fatalf("PurchaseOrder filter for manager with purchase_orders scaffold view: expected 200, got %d (body=%s)", purchaseOrderResp.Code, purchaseOrderResp.Body.String())
	}

	goodsReceiptResp := doEntityPost(t, handler, "/GoodsReceipt/list", map[string]any{"page": 1, "size": 10})
	if goodsReceiptResp.Code != http.StatusOK {
		t.Fatalf("GoodsReceipt list for manager with goods_receipts scaffold view: expected 200, got %d (body=%s)", goodsReceiptResp.Code, goodsReceiptResp.Body.String())
	}
}

// TestRoleMatrixParityEntitiesInProduction exercises entity-name checks (not raw resource
// checks) for a sample of frontend-matrix resources that previously 403'd in production because
// the underlying role grant was missing entirely (see docs/planning role_permission_parity plan).
func TestRoleMatrixParityEntitiesInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	h := &EntityHandler{auth: testPlatformAuthPort{}}

	cases := []struct {
		role   string
		entity string
		action string
	}{
		{"inventory_staff", "Warehouse", plugincaps.ActionView},
		{"inventory_clerk", "Warehouse", plugincaps.ActionView},
		{"supervisor", "Register", plugincaps.ActionView},
		{"supervisor", "GiftCard", plugincaps.ActionView},
		{"cashier", "Invoice", plugincaps.ActionView},
		{"cashier", "LoyaltyProgram", plugincaps.ActionView},
		{"sales_rep", "Quotation", plugincaps.ActionCreate},
		{"sales_rep", "CustomerGroup", plugincaps.ActionEdit},
		{"inventory_manager", "SerialNumber", plugincaps.ActionCreate},
		{"inventory_manager", "Category", plugincaps.ActionDelete},
		{"accountant", "Product", plugincaps.ActionView},
		{"accountant", "Customer", plugincaps.ActionView},
	}
	for _, tc := range cases {
		if !h.checkPermission(entityPermissionRequest(tc.role), tc.entity, tc.action) {
			t.Errorf("%s should have %s %s (frontend role matrix parity)", tc.role, tc.entity, tc.action)
		}
	}
}

// TestNotificationEntityWidenedForShellRoles pins that every role using the app shell (session
// roles + KB roles) can create/edit Notification entities in production (background
// createNotification + mark-as-read), while the customer portal role stays view-only.
func TestNotificationEntityWidenedForShellRoles(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	h := &EntityHandler{auth: testPlatformAuthPort{}}

	shellRoles := []string{
		"manager", "supervisor", "cashier", "pos_cashier", "pos_user", "sales_rep",
		"inventory_staff", "inventory_clerk", "inventory_manager", "accountant",
		"viewer", "read_only", "kb_admin", "kb_editor", "kb_author", "kb_reviewer",
	}
	for _, role := range shellRoles {
		if !h.checkPermission(entityPermissionRequest(role), "Notification", plugincaps.ActionCreate) {
			t.Errorf("%s should have Notification create in production", role)
		}
		if !h.checkPermission(entityPermissionRequest(role), "Notification", plugincaps.ActionEdit) {
			t.Errorf("%s should have Notification edit (mark-as-read) in production", role)
		}
	}

	if !h.checkPermission(entityPermissionRequest("customer"), "Notification", plugincaps.ActionView) {
		t.Error("customer should have Notification view")
	}
	if h.checkPermission(entityPermissionRequest("customer"), "Notification", plugincaps.ActionCreate) {
		t.Error("customer must not have Notification create")
	}
}
