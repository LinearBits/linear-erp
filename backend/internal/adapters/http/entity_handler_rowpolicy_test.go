package http

import (
	"context"
	"net/http"
	"testing"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func entityHandlerWithManagerScope(repo repository.EntityRepository) http.Handler {
	return entityHandlerWithRoleScope(repo, "manager")
}

func entityHandlerWithRoleScope(repo repository.EntityRepository, role string) http.Handler {
	h := NewEntityHandler(crud.NewCRUDPort(repo), testutil.NoOpTxManager{}, nil, testutil.BusOutbox{}, testPlatformAuthPort{}).Routes()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := tenant.Scope{
			TenantID:  "test-tenant",
			CompanyID: "test-company",
			UserID:    "test-user",
			Role:      role,
		}
		ctx := tenant.WithScope(r.Context(), scope)
		ctx = platformhttp.WithClaimsForTest(
			ctx,
			&platformauth.Claims{UserID: scope.UserID, TenantID: scope.TenantID, Role: scope.Role},
		)
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

func TestEntityHandler_RowPolicyBlocksUserRoleHierarchyViolation(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithRoleScope(repo, "tenant_admin")

	resp := doEntityPost(t, handler, "/UserRole/", map[string]any{
		"role_type": "platform_admin",
		"status":    "active",
	})
	if resp.Code != http.StatusMethodNotAllowed {
		t.Fatalf("create UserRole: expected 405, got %d (body=%s)", resp.Code, resp.Body.String())
	}
	if len(repo.data["UserRole"]) > 0 {
		t.Fatal("expected rowpolicy to block create before repository write")
	}
}

func TestEntityHandler_RowPolicyBulkCreateBlocksUserRole(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithRoleScope(repo, "tenant_admin")

	resp := doEntityPost(t, handler, "/UserRole/bulk-create", map[string]any{
		"items": []map[string]any{
			{"role_type": "platform_admin", "status": "active"},
		},
	})
	if resp.Code != http.StatusMethodNotAllowed {
		t.Fatalf("bulk-create UserRole: expected 405, got %d (body=%s)", resp.Code, resp.Body.String())
	}
	if len(repo.data["UserRole"]) > 0 {
		t.Fatal("expected rowpolicy to block bulk create before repository write")
	}
}

func TestEntityHandler_RowPolicyBlocksUserRoleUpdate(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithRoleScope(repo, "tenant_admin")

	_, _ = repo.Create(context.Background(), "UserRole", map[string]any{
		"id":        "ur-1",
		"role_type": "cashier",
		"status":    "active",
	})

	resp := doEntityPatch(t, handler, "/UserRole/ur-1", map[string]any{
		"role_type": "company_admin",
	})
	if resp.Code != http.StatusMethodNotAllowed {
		t.Fatalf("update UserRole: expected 405, got %d (body=%s)", resp.Code, resp.Body.String())
	}
}

func TestEntityHandler_GenericUserSessionWritesAreReadOnly(t *testing.T) {
	repo := newMockRepo()
	handler := entityHandlerWithRoleScope(repo, "tenant_admin")

	deleteResp := doEntityDelete(t, handler, "/UserSession/session-1")
	if deleteResp.Code != http.StatusMethodNotAllowed {
		t.Fatalf("delete UserSession: expected 405, got %d (body=%s)", deleteResp.Code, deleteResp.Body.String())
	}
	bulkResp := doEntityPost(t, handler, "/UserSession/bulk-delete", map[string]any{
		"ids": []string{"session-1", "session-2"},
	})
	if bulkResp.Code != http.StatusMethodNotAllowed {
		t.Fatalf("bulk-delete UserSession: expected 405, got %d (body=%s)", bulkResp.Code, bulkResp.Body.String())
	}
}
