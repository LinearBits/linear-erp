//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const (
	itTenantID        = testutil.EntityIntTenantUUID
	itCompanyID       = "b1000003-0003-4003-8003-000000000003"
	itProductID       = "d1000003-0003-4003-8003-000000000001"
	itCustomerID      = "d1000003-0003-4003-8003-000000000002"
	itCategoryID      = "d1000003-0003-4003-8003-000000000003"
	itTaskID          = "d1000003-0003-4003-8003-000000000004"
	itProductFlowID   = "d1000003-0003-4003-8003-000000000005"
	itSearchProductID = "d1000003-0003-4003-8003-000000000006"
)

func ensureIntegrationTenantAndCompany(ctx context.Context, t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, itTenantID, itCompanyID, "Integration Test Tenant", "Integration Test Company")
}

// cleanupEntityHandlerITRows removes fixed-ID rows from prior runs so entity CRUD tests stay idempotent.
func cleanupEntityHandlerITRows(ctx context.Context, t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	_, _ = db.Exec(ctx, `DELETE FROM tasks WHERE id = $1`, itTaskID)
	_, _ = db.Exec(ctx, `DELETE FROM products WHERE id = $1`, itProductID)
	_, _ = db.Exec(ctx, `DELETE FROM customers WHERE id = $1`, itCustomerID)
	_, _ = db.Exec(ctx, `DELETE FROM categories WHERE id = $1`, itCategoryID)
}

func entityHandlerWithIntegrationScope(repo repository.EntityRepository) http.Handler {
	h := adaptershttp.NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).Routes()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.Scope{TenantID: itTenantID, CompanyID: itCompanyID, UserID: "it-user", Role: "admin"}
		ctx := tenant.WithScope(r.Context(), scope)
		ctx = platformhttp.WithClaimsForTest(
			ctx,
			&platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role},
		)
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

func TestEntityHandlerAllCoreEntitiesHTTPFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db := testutil.OpenIntegrationPool(t, ctx)

	ensureIntegrationTenantAndCompany(ctx, t, db)
	cleanupEntityHandlerITRows(ctx, t, db)

	entityRepo := repository.NewPostgresEntityRepository(db)
	handler := entityHandlerWithIntegrationScope(entityRepo)

	entities := []struct {
		Entity  string
		Create  map[string]any
		IDField string
	}{
		{"Product", map[string]any{"id": itProductID, "name": "Integration Product"}, "id"},
		{"Customer", map[string]any{"id": itCustomerID, "full_name": "Integration Customer"}, "id"},
		{"Category", map[string]any{"id": itCategoryID, "name": "Integration Category"}, "id"},
		{"Task", map[string]any{"id": itTaskID, "title": "Integration Task"}, "id"},
	}

	for _, tc := range entities {
		t.Run(tc.Entity, func(t *testing.T) {
			createResp := doEntityPostIT(t, handler, "/"+tc.Entity+"/", tc.Create)
			if createResp.Code != http.StatusCreated && createResp.Code != http.StatusOK {
				t.Fatalf("create: expected 201, got %d: %s", createResp.Code, createResp.Body.String())
			}

			id, _ := tc.Create[tc.IDField].(string)
			getResp := doEntityGetIT(t, handler, "/"+tc.Entity+"/"+id)
			if getResp.Code != http.StatusOK {
				t.Fatalf("get: expected 200, got %d: %s", getResp.Code, getResp.Body.String())
			}

			listResp := doEntityPostIT(t, handler, "/"+tc.Entity+"/list", nil)
			if listResp.Code != http.StatusOK {
				t.Fatalf("list: expected 200, got %d: %s", listResp.Code, listResp.Body.String())
			}
		})
	}
}

func TestEntityHandlerDBBackedProductHTTPFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	db := testutil.OpenIntegrationPool(t, ctx)
	ensureIntegrationTenantAndCompany(ctx, t, db)

	_, _ = db.Exec(ctx, "DELETE FROM products WHERE id = $1", itProductFlowID)

	handler := entityHandlerWithIntegrationScope(repository.NewPostgresEntityRepository(db))

	createResp := doEntityPostIT(t, handler, "/Product/", map[string]any{
		"id":   itProductFlowID,
		"name": "Integration Product",
	})
	if createResp.Code != http.StatusCreated && createResp.Code != http.StatusOK {
		t.Fatalf("expected create 201, got %d", createResp.Code)
	}

	getResp := doEntityGetIT(t, handler, "/Product/"+itProductFlowID)
	if getResp.Code != http.StatusOK {
		t.Fatalf("expected get 200, got %d", getResp.Code)
	}

	searchResp := doEntityPostIT(t, handler, "/Product/search", map[string]any{
		"q": "integration",
	})
	if searchResp.Code != http.StatusOK {
		t.Fatalf("expected search 200, got %d", searchResp.Code)
	}
}

func TestEntitySearchHTTPFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	db := testutil.OpenIntegrationPool(t, ctx)

	ensureIntegrationTenantAndCompany(ctx, t, db)

	entityRepo := repository.NewPostgresEntityRepository(db)
	handler := entityHandlerWithIntegrationScope(entityRepo)

	doEntityPostIT(t, handler, "/Product/", map[string]any{
		"id": itSearchProductID, "name": "Searchable Widget",
	})

	searchTests := []struct {
		Entity string
		Query  string
	}{
		{"Product", "widget"},
		{"Product", "searchable"},
		{"Customer", "test"},
	}

	for _, tc := range searchTests {
		t.Run(tc.Entity+"_"+tc.Query, func(t *testing.T) {
			resp := doEntityPostIT(t, handler, "/"+tc.Entity+"/search", map[string]any{
				"q": tc.Query,
			})
			if resp.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", resp.Code, resp.Body.String())
			}
		})
	}
}

func TestEntityHandler_UserRoleFilter_WithFields_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db := testutil.OpenIntegrationPool(t, ctx)
	ensureIntegrationTenantAndCompany(ctx, t, db)

	entityRepo := repository.NewPostgresEntityRepository(db)
	handler := entityHandlerWithIntegrationScope(entityRepo)

	resp := doEntityPostIT(t, handler, "/UserRole/filter", map[string]any{
		"filters": map[string]any{
			"is_active": true,
		},
		"fields": []string{"auth_user_id", "role_type"},
		"page":   1,
		"size":   10,
	})
	if resp.Code != http.StatusOK {
		t.Fatalf("UserRole filter with fields: expected 200, got %d: %s", resp.Code, resp.Body.String())
	}
}

func doEntityPostIT(t *testing.T, h http.Handler, path string, body any) *httptest.ResponseRecorder {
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

func doEntityGetIT(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
