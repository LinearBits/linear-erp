package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type testPlatformAuthPort struct{}

func (testPlatformAuthPort) Authorize(ctx context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	if err := (testPlatformAuthPort{}).CheckPermission(ctx, req.Resource, req.Action); err != nil {
		return plugincaps.AuthorizeResult{Allowed: false, Reason: err.Error()}
	}
	return plugincaps.AuthorizeResult{Allowed: true}
}

func (testPlatformAuthPort) CheckPermission(ctx context.Context, resource, action string) error {
	normalized := platformauth.NormalizeAction(action)
	if normalized == "" {
		normalized = platformauth.ActionView
	}
	return platformauth.CheckPermission(ctx, resource, normalized)
}

func (testPlatformAuthPort) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	normalized := platformauth.NormalizeAction(action)
	if normalized == "" {
		normalized = platformauth.ActionView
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
	return true
}

func (testPlatformAuthPort) StripUnpermittedFields(ctx context.Context, entity string, data map[string]any, action string) map[string]any {
	return data
}

func (testPlatformAuthPort) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return item
}

func (testPlatformAuthPort) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return filters
}

// withAdminScope injects tenant scope + auth claims with admin role so contract tests pass RBAC.
func withAdminScope(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.Scope{
			TenantID:  "contract-tenant",
			CompanyID: "contract-company",
			UserID:    "contract-user",
			Role:      "admin",
		}
		ctx := tenant.WithScope(r.Context(), scope)
		ctx = platformhttp.WithClaimsForTest(
			ctx,
			&platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role},
		)
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

func TestAPIContract(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	if testing.Short() {
		t.Skip("skipping contract test in short mode")
	}

	repo := newMockRepoForContract()
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{Repo: repo, Registry: functions.NewRegistry(), Authz: authztest.DenyAll{}})
	if err != nil {
		t.Fatalf("new function handler: %v", err)
	}
	handler := withAdminScope(fh.Routes())

	t.Run("unregistered function returns 403 with error message", func(t *testing.T) {
		body, _ := json.Marshal(map[string]any{"foo": "bar"})
		req := httptest.NewRequest(http.MethodPost, "/NonExistentFunction123", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		want := http.StatusForbidden
		if rec.Code != want {
			t.Fatalf("expected %d for unregistered function, got %d: %s", want, rec.Code, rec.Body.String())
		}
	})

	t.Run("invalid JSON returns 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/someFunction", bytes.NewReader([]byte("not json")))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid JSON, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestEntityContract_NewEntities(t *testing.T) {
	entities := []string{
		"StockTransfer", "StockCount", "Batch",
		"Quotation", "Expense", "Budget",
		"Project", "Coupon",
		"CustomerSegment",
	}
	for _, entity := range entities {
		state := entitypolicy.EntitySupportStatePublic(entity)
		if state != "implemented" {
			t.Errorf("expected %q to be implemented, got %s", entity, state)
		}
	}
}

// ---------- Entity CRUD response shape contracts ----------

func TestEntityContract_GetReturnsItem(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping contract test in short mode")
	}

	repo := newMockRepoForContract()
	ctx := context.Background()
	ctx = tenant.WithScope(
		ctx,
		tenant.Scope{
			TenantID:  "contract-tenant",
			CompanyID: "contract-company",
			UserID:    "contract-user",
			Role:      "admin",
		},
	)
	_, _ = repo.Create(ctx, "Product", map[string]any{"id": "p-1", "name": "Widget"})

	eh := adaptershttp.NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{})
	handler := withAdminScope(eh.Routes())

	req := httptest.NewRequest(http.MethodGet, "/Product/p-1", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
	data, ok := resp["data"]
	if !ok {
		t.Fatal("response missing 'data' field")
	}
	item, ok := data.(map[string]any)
	if !ok {
		t.Fatalf("expected data to be an object, got %T", data)
	}
	if item["id"] != "p-1" {
		t.Errorf("expected id=p-1, got %v", item["id"])
	}
}

func TestEntityContract_CreateReturnsCreatedItem(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping contract test in short mode")
	}

	repo := newMockRepoForContract()
	eh := adaptershttp.NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{})
	handler := withAdminScope(eh.Routes())

	body, _ := json.Marshal(map[string]any{"id": "p-new", "name": "New Widget"})
	req := httptest.NewRequest(http.MethodPost, "/Product/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
	data, ok := resp["data"].(map[string]any)
	if !ok {
		t.Fatal("response missing 'data' object")
	}
	if data["id"] != "p-new" {
		t.Errorf("expected id=p-new, got %v", data["id"])
	}
	if data["name"] != "New Widget" {
		t.Errorf("expected name=New Widget, got %v", data["name"])
	}
}

func TestEntityContract_DeleteReturnsIDAndDeleted(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping contract test in short mode")
	}

	repo := newMockRepoForContract()
	ctx := context.Background()
	ctx = tenant.WithScope(
		ctx,
		tenant.Scope{
			TenantID:  "contract-tenant",
			CompanyID: "contract-company",
			UserID:    "contract-user",
			Role:      "admin",
		},
	)
	_, _ = repo.Create(ctx, "Product", map[string]any{"id": "p-del", "name": "To Delete"})

	eh := adaptershttp.NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{})
	handler := withAdminScope(eh.Routes())

	req := httptest.NewRequest(http.MethodDelete, "/Product/p-del", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
	data, ok := resp["data"].(map[string]any)
	if !ok {
		t.Fatal("response missing 'data' object")
	}
	if data["id"] != "p-del" {
		t.Errorf("expected id=p-del, got %v", data["id"])
	}
	if data["deleted"] != true {
		t.Errorf("expected deleted=true, got %v", data["deleted"])
	}
}

// ---------- Function endpoint response shape ----------

func TestFunctionContract_ValidFunctionResponseShape(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	if testing.Short() {
		t.Skip("skipping contract test in short mode")
	}

	repo := newMockRepoForContract()
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{Repo: repo, Registry: functions.NewRegistry(), Authz: authztest.DenyAll{}})
	if err != nil {
		t.Fatalf("new function handler: %v", err)
	}
	handler := withAdminScope(fh.Routes())

	body, _ := json.Marshal(map[string]any{"foo": "bar"})
	req := httptest.NewRequest(http.MethodPost, "/NonExistent", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	want := http.StatusForbidden
	if rec.Code != want {
		t.Fatalf("expected %d, got %d", want, rec.Code)
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
	if _, ok := resp["error"].(string); !ok {
		t.Fatalf("error response missing top-level 'error' string, got %T", resp["error"])
	}
	for _, field := range []string{"type", "title", "status", "detail", "code"} {
		if _, has := resp[field]; !has {
			t.Errorf("error response missing RFC 7807 '%s' field", field)
		}
	}
}

// ---------- Error response envelope ----------

func TestErrorContract_Envelope(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping contract test in short mode")
	}

	repo := newMockRepoForContract()
	eh := adaptershttp.NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{})
	handler := withAdminScope(eh.Routes())

	req := httptest.NewRequest(http.MethodGet, "/Product/does-not-exist", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	errText, ok := resp["error"].(string)
	if !ok || errText == "" {
		t.Fatalf("error response must contain non-empty top-level 'error' string, got %#v", resp["error"])
	}
	for _, field := range []string{"type", "title", "status", "detail", "code"} {
		if _, has := resp[field]; !has {
			t.Errorf("error response missing RFC 7807 '%s' field", field)
		}
	}
	if _, hasData := resp["data"]; hasData {
		t.Error("error response should not contain 'data' field")
	}
}

// ---------- Pagination response shapes ----------

func TestPaginationContract_ListResponseMeta(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping contract test in short mode")
	}

	repo := newMockRepoForContract()
	ctx := context.Background()
	ctx = tenant.WithScope(
		ctx,
		tenant.Scope{
			TenantID:  "contract-tenant",
			CompanyID: "contract-company",
			UserID:    "contract-user",
			Role:      "admin",
		},
	)
	for i := 0; i < 5; i++ {
		_, _ = repo.Create(ctx, "Product", map[string]any{
			"id":   fmt.Sprintf("pg-%d", i),
			"name": fmt.Sprintf("Item %d", i),
		})
	}

	eh := adaptershttp.NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{})
	handler := withAdminScope(eh.Routes())

	body, _ := json.Marshal(map[string]any{"limit": 2, "page": 1})
	req := httptest.NewRequest(http.MethodPost, "/Product/list", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	data, ok := resp["data"]
	if !ok {
		t.Fatal("paginated response missing 'data' field")
	}
	items, ok := data.([]any)
	if !ok {
		t.Fatalf("expected data to be array, got %T", data)
	}
	if len(items) == 0 {
		t.Error("expected at least one item in data array")
	}

	meta, ok := resp["meta"].(map[string]any)
	if !ok {
		t.Fatal("paginated response missing 'meta' object")
	}
	for _, field := range []string{"total", "page", "size"} {
		if _, has := meta[field]; !has {
			t.Errorf("meta missing '%s' field", field)
		}
	}
}

func TestPaginationContract_EmptyListReturnsEmptyArray(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping contract test in short mode")
	}

	repo := newMockRepoForContract()
	eh := adaptershttp.NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{})
	handler := withAdminScope(eh.Routes())

	body, _ := json.Marshal(map[string]any{"limit": 10, "page": 1})
	req := httptest.NewRequest(http.MethodPost, "/Product/list", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	data, ok := resp["data"].([]any)
	if !ok {
		t.Fatal("expected data to be array")
	}
	if len(data) != 0 {
		t.Errorf("expected empty array, got %d items", len(data))
	}

	meta, ok := resp["meta"].(map[string]any)
	if !ok {
		t.Fatal("response missing 'meta'")
	}
	totalVal, _ := meta["total"].(float64)
	if totalVal != 0 {
		t.Errorf("expected total=0, got %v", totalVal)
	}
}

func newMockRepoForContract() repository.EntityRepository {
	return &mockRepoForContract{data: map[string]map[string]map[string]any{}}
}

type mockRepoForContract struct {
	data map[string]map[string]map[string]any
}

func (m *mockRepoForContract) List(
	_ context.Context,
	entity string,
	_ map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	bucket := m.data[entity]
	if bucket == nil {
		return []map[string]any{}, 0, nil
	}
	items := make([]map[string]any, 0, len(bucket))
	for _, v := range bucket {
		items = append(items, v)
	}
	start := int(offset)
	if start > len(items) {
		start = len(items)
	}
	end := start + int(limit)
	if end > len(items) {
		end = len(items)
	}
	if limit == 0 {
		return items, int64(len(items)), nil
	}
	return items[start:end], int64(len(items)), nil
}

func (m *mockRepoForContract) ListForUpdate(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	return m.List(ctx, entity, filters, limit, offset)
}

func (m *mockRepoForContract) ListWithCursor(
	_ context.Context,
	entity string,
	_ map[string]any,
	limit int32,
	_ string,
) ([]map[string]any, int64, int64, error) {
	items, total, err := m.List(context.Background(), entity, nil, limit, 0)
	return items, total, 0, err
}

func (m *mockRepoForContract) Get(_ context.Context, entity, id string) (map[string]any, error) {
	if m.data[entity] == nil || m.data[entity][id] == nil {
		return nil, errNotFound
	}
	return m.data[entity][id], nil
}

func (m *mockRepoForContract) Create(_ context.Context, entity string, payload map[string]any) (map[string]any, error) {
	if m.data[entity] == nil {
		m.data[entity] = map[string]map[string]any{}
	}
	id, _ := payload["id"].(string)
	cpy := make(map[string]any)
	for k, v := range payload {
		cpy[k] = v
	}
	m.data[entity][id] = cpy
	return cpy, nil
}

func (m *mockRepoForContract) Update(
	_ context.Context,
	entity, id string,
	payload map[string]any,
) (map[string]any, error) {
	existing, err := m.Get(context.Background(), entity, id)
	if err != nil {
		return nil, err
	}
	for k, v := range payload {
		existing[k] = v
	}
	return existing, nil
}

func (m *mockRepoForContract) Delete(_ context.Context, entity, id string) (bool, error) {
	if m.data[entity] == nil {
		return false, nil
	}
	_, ok := m.data[entity][id]
	delete(m.data[entity], id)
	return ok, nil
}

func (m *mockRepoForContract) HardDelete(ctx context.Context, entity, id string) (bool, error) {
	return m.Delete(ctx, entity, id)
}

func (m *mockRepoForContract) Archive(_ context.Context, entity, id string, _ string) (map[string]any, error) {
	if m.data[entity] == nil {
		return nil, nil
	}
	row, ok := m.data[entity][id]
	if !ok {
		return nil, nil
	}
	row["archived"] = true
	return row, nil
}

func (m *mockRepoForContract) Restore(_ context.Context, entity, id string) (map[string]any, error) {
	if m.data[entity] == nil {
		return nil, nil
	}
	row, ok := m.data[entity][id]
	if !ok {
		return nil, nil
	}
	row["archived"] = false
	return row, nil
}

func (m *mockRepoForContract) Void(_ context.Context, entity, id string, _ string) (map[string]any, error) {
	if m.data[entity] == nil {
		return nil, nil
	}
	row, ok := m.data[entity][id]
	if !ok {
		return nil, nil
	}
	row["voided_at"] = "now"
	return row, nil
}

func (m *mockRepoForContract) Search(
	_ context.Context,
	entity, query string,
	_ []string,
	limit int32,
) ([]map[string]any, error) {
	bucket := m.data[entity]
	out := []map[string]any{}
	q := strings.ToLower(query)
	for _, row := range bucket {
		if name, ok := row["name"].(string); ok && strings.Contains(strings.ToLower(name), q) {
			out = append(out, row)
		}
	}
	if limit > 0 && len(out) > int(limit) {
		out = out[:limit]
	}
	return out, nil
}

func (m *mockRepoForContract) ListData(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, error) {
	items, _, err := m.List(ctx, entity, filters, limit, offset)
	return items, err
}

func (m *mockRepoForContract) Count(_ context.Context, entity string, _ map[string]any) (int64, error) {
	if m.data[entity] == nil {
		return 0, nil
	}
	return int64(len(m.data[entity])), nil
}

func (m *mockRepoForContract) SearchPage(
	ctx context.Context,
	entity, query string,
	searchFields []string,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	items, err := m.Search(ctx, entity, query, searchFields, limit)
	return items, int64(len(items)), err
}

func (m *mockRepoForContract) SearchPageData(
	ctx context.Context,
	entity, query string,
	searchFields []string,
	limit, offset int32,
) ([]map[string]any, error) {
	return m.Search(ctx, entity, query, searchFields, limit)
}

func (m *mockRepoForContract) SearchCount(
	ctx context.Context,
	entity, query string,
	searchFields []string,
) (int64, error) {
	items, err := m.Search(ctx, entity, query, searchFields, 0)
	return int64(len(items)), err
}

func (m *mockRepoForContract) QueryEntityPage(
	_ context.Context,
	_ string,
	_ plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	return plugincaps.QueryPageResult{}, nil
}

func (m *mockRepoForContract) QueryEntityData(ctx context.Context, entity string, params plugincaps.QueryPageParams, cb func(map[string]any) error) error {
	return nil
}

func (m *mockRepoForContract) CountEntity(
	_ context.Context,
	entity string,
	_ plugincaps.QueryPageParams,
) (int64, error) {
	if m.data[entity] == nil {
		return 0, nil
	}
	return int64(len(m.data[entity])), nil
}

func (m *mockRepoForContract) QueryAnalytical(
	context.Context,
	string,
	plugincaps.Pagination,
	map[string]any,
	[]plugincaps.GroupOption,
	[]plugincaps.AggregationOption,
) ([]map[string]any, error) {
	return []map[string]any{}, nil
}

func (m *mockRepoForContract) Sum(_ context.Context, entity, column string, _ map[string]any) (float64, error) {
	return 0, nil
}

func (m *mockRepoForContract) MaxUpdatedAt(_ context.Context, _ string, _ map[string]any) (*time.Time, error) {
	return nil, nil
}

func (m *mockRepoForContract) ResolveRegisterHome(_ context.Context, registerID string) (string, string, error) {
	for _, bucket := range m.data {
		if item, ok := bucket[registerID]; ok {
			tid, _ := item["tenant_id"].(string)
			cid, _ := item["company_id"].(string)
			if tid != "" && cid != "" {
				return tid, cid, nil
			}
		}
	}
	return "", "", errNotFound
}

var errNotFound = errors.New("not found")
