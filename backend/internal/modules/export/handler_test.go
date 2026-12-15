package export

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	exporthttp "github.com/LinearBits/linear-erp/internal/modules/export/handlers/http"
	"github.com/LinearBits/linear-erp/internal/modules/export/service"
	exporttypes "github.com/LinearBits/linear-erp/internal/modules/export/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func exportHandler(exportSvc exporttypes.ExportService, authz plugincaps.AuthorizationPort) http.Handler {
	r := chi.NewRouter()
	exporthttp.NewRoutes(exportSvc, authz).Mount(r)
	return r
}

func exportHandlerWithAdminScope(repo plugincaps.CRUDPort, maxRows int64) http.Handler {
	exportSvc := service.NewService(exportTestDeps(repo), maxRows)
	h := exportHandler(exportSvc, authztest.RealAuthorizationPort())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"}
		ctx := tenant.WithScope(r.Context(), scope)
		ctx = platformhttp.WithClaimsForTest(
			ctx,
			&authcore.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role},
		)
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

func TestExportHandler_Contract(t *testing.T) {
	entitypolicy.RegisterEntitySupport("product", entitypolicy.SupportImplemented)
	entitypolicy.RegisterEntitySupport("customer", entitypolicy.SupportImplemented)
	repo := testutil.NewMockEntityRepository()
	_, _ = repo.Create(context.Background(), "product", map[string]any{"id": "p1", "name": "Product 1"})
	handler := exportHandlerWithAdminScope(crud.NewCRUDPort(repo), 1000)

	t.Run("POST with entity_name and format returns 200", func(t *testing.T) {
		body, _ := json.Marshal(map[string]any{
			"entity_name": "product",
			"format":      "csv",
		})
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Content-Type") != "text/csv; charset=utf-8" {
			t.Errorf("expected text/csv, got %s", rec.Header().Get("Content-Type"))
		}
	})

	t.Run("POST with format json returns 200", func(t *testing.T) {
		body, _ := json.Marshal(map[string]any{
			"entity_name": "product",
			"format":      "json",
		})
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" && ct != "application/json; charset=utf-8" {
			t.Errorf("expected application/json, got %s", ct)
		}
	})

	t.Run("missing entity_name returns 400", func(t *testing.T) {
		body, _ := json.Marshal(map[string]any{"format": "csv"})
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("invalid format returns 400", func(t *testing.T) {
		body, _ := json.Marshal(map[string]any{
			"entity_name": "product",
			"format":      "xml",
		})
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	// The role's export permission decides: a viewer exports products
	// (product:export) but not customers (view only).
	t.Run("export follows the role's export permission", func(t *testing.T) {
		exportSvc := service.NewService(exportTestDeps(crud.NewCRUDPort(repo)), 1000)
		h := exportHandler(exportSvc, authztest.RealAuthorizationPort())
		scope := tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "viewer"}
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := tenant.WithScope(r.Context(), scope)
			ctx = platformhttp.WithClaimsForTest(
				ctx,
				&authcore.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role},
			)
			h.ServeHTTP(w, r.WithContext(ctx))
		})
		for entity, want := range map[string]int{"product": http.StatusOK, "customer": http.StatusForbidden} {
			body, _ := json.Marshal(map[string]any{"entity_name": entity, "format": "csv"})
			req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != want {
				t.Fatalf("viewer export %s: expected %d, got %d (%s)", entity, want, rec.Code, rec.Body.String())
			}
		}
	})
}
