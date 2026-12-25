//go:build integration

package platformadmin

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	postgres "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestPlatformFunctions runs the operator functions as the RLS-bound role.
func TestPlatformFunctions(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID := uuid.NewString()
	if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Doomed Co')`, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM workspace_deletions WHERE tenant_id = $1`, tenantID)
		_, _ = admin.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	reg := functions.NewRegistry()
	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	cfg := config.Config{WorkspaceDeletionGraceDays: 30, WorkspaceExportKeepDays: 7, FileUploadDir: t.TempDir()}
	RegisterFunctions(reg, pool, nil, nil, workspacedata.New(cfg, pool, postgres.NewTxManager(pool)))
	call := func(ctx context.Context, name string, payload any) (any, error) {
		raw, _ := json.Marshal(payload)
		return reg.Dispatch(ctx, name, raw)
	}
	operator := tenant.WithScope(ctx, tenant.Scope{UserID: "op-1", Role: "platform_admin"})
	tenantAdmin := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: "u-1", Role: "tenant_admin"})

	if _, err := call(tenantAdmin, "getPlatformTenants", struct{}{}); !apperr.IsForbidden(err) {
		t.Fatalf("tenant admin read the platform tenant list: %v", err)
	}
	if _, err := call(tenantAdmin, "platformSetTenantActive", map[string]any{"tenant_id": tenantID, "active": false}); !apperr.IsForbidden(err) {
		t.Fatalf("tenant admin suspended a tenant: %v", err)
	}
	if _, err := call(tenantAdmin, "platformDeleteTenant", map[string]string{"tenant_id": tenantID, "confirmation_name": "Doomed Co"}); !apperr.IsForbidden(err) {
		t.Fatalf("tenant admin deleted a tenant: %v", err)
	}
	// A deleted user is not counted.
	userIDs := []string{uuid.NewString(), uuid.NewString()}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM workspace_members WHERE id = ANY($1::uuid[])`, userIDs)
	})
	for i, id := range userIDs {
		var deletedAt any
		if i == 1 {
			deletedAt = time.Now()
		}
		if _, err := admin.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, deleted_at) VALUES ($1, $2, $3, 'not-a-login-hash', $4)`,
			id, tenantID, id+"@example.test", deletedAt); err != nil {
			t.Fatal(err)
		}
	}
	summaryOf := func() map[string]any {
		t.Helper()
		list, err := call(operator, "getPlatformTenants", struct{}{})
		if err != nil {
			t.Fatalf("operator tenant list: %v", err)
		}
		for _, row := range list.([]map[string]any) {
			if row["id"] == tenantID {
				return row
			}
		}
		t.Fatalf("tenant %s missing from the list", tenantID)
		return nil
	}
	if row := summaryOf(); row["user_count"] != float64(1) || row["company_count"] != float64(0) || row["is_active"] != true {
		t.Fatalf("summary = %v, want one live user, no companies, active", row)
	}
	if _, err := call(operator, "platformSetTenantActive", map[string]any{"tenant_id": tenantID}); !apperr.IsBadRequest(err) {
		t.Fatalf("set active without a value: %v", err)
	}
	if _, err := call(operator, "platformSetTenantActive", map[string]any{"tenant_id": tenantID, "active": false}); err != nil {
		t.Fatalf("operator suspend: %v", err)
	}
	if row := summaryOf(); row["is_active"] != false {
		t.Fatalf("suspended tenant still active: %v", row)
	}
	if _, err := call(operator, "platformSetTenantActive", map[string]any{"tenant_id": tenantID, "active": true}); err != nil {
		t.Fatalf("operator reactivate: %v", err)
	}
	if _, err := call(operator, "platformDeleteTenant", map[string]string{"tenant_id": tenantID, "confirmation_name": "Wrong"}); err == nil {
		t.Fatal("deleted with a wrong confirmation name")
	}
	// Scoped to another tenant, the action is refused: it would be audited under the wrong one.
	elsewhere := tenant.WithScope(ctx, tenant.Scope{TenantID: uuid.NewString(), UserID: "op-1", Role: "platform_admin"})
	if _, err := call(elsewhere, "platformSetTenantActive", map[string]any{"tenant_id": tenantID, "active": false}); !apperr.IsBadRequest(err) {
		t.Fatalf("suspend scoped to another tenant: %v", err)
	}
	if _, err := call(elsewhere, "platformDeleteTenant", map[string]string{"tenant_id": tenantID, "confirmation_name": "Doomed Co"}); !apperr.IsBadRequest(err) {
		t.Fatalf("delete scoped to another tenant: %v", err)
	}
	if row := summaryOf(); row["is_active"] != true {
		t.Fatalf("a refused action changed the tenant: %v", row)
	}
	if _, err := call(operator, "platformDeleteTenant", map[string]string{"tenant_id": tenantID, "confirmation_name": " "}); !apperr.IsBadRequest(err) {
		t.Fatalf("delete without a typed name: %v", err)
	}
	for _, name := range []string{"platformSetTenantActive", "platformDeleteTenant"} {
		if _, err := call(operator, name, map[string]any{"tenant_id": "not-a-uuid", "active": false, "confirmation_name": "Doomed Co"}); !apperr.IsBadRequest(err) {
			t.Fatalf("%s with a malformed tenant id: want a validation error, got %v", name, err)
		}
	}
	if _, err := call(operator, "platformDeleteTenant", map[string]string{"tenant_id": tenantID, "confirmation_name": "Doomed Co"}); err != nil {
		t.Fatalf("operator delete: %v", err)
	}
	var deleted bool
	if err := admin.QueryRow(ctx, `SELECT deleted_at IS NOT NULL AND NOT is_active FROM tenants WHERE id = $1`, tenantID).Scan(&deleted); err != nil || !deleted {
		t.Fatalf("tenant not soft-deleted (err %v)", err)
	}
	if _, err := call(operator, "platformDeleteTenant", map[string]string{"tenant_id": tenantID, "confirmation_name": "Doomed Co"}); !apperr.IsNotFound(err) {
		t.Fatalf("second delete: %v", err)
	}

	one := map[string]any{"tenant_id": tenantID}
	hold := map[string]any{"tenant_id": tenantID, "hold": true, "reason": "Court order"}
	for name, payload := range map[string]any{
		"getPlatformDeletedWorkspaces": struct{}{}, "getPlatformDeletedWorkspaceContents": one,
		"platformRestoreTenant": one, "platformHoldWorkspaceErasure": hold,
	} {
		if _, err := call(tenantAdmin, name, payload); !apperr.IsForbidden(err) {
			t.Fatalf("tenant admin called %s: %v", name, err)
		}
	}
	if _, err := call(operator, "platformHoldWorkspaceErasure", map[string]any{"tenant_id": tenantID, "hold": true}); !apperr.IsBadRequest(err) {
		t.Fatalf("hold without a reason: %v", err)
	}
	if _, err := call(operator, "platformHoldWorkspaceErasure", hold); err != nil {
		t.Fatalf("hold: %v", err)
	}
	found := func() *workspacedata.Deletion {
		t.Helper()
		list, err := call(operator, "getPlatformDeletedWorkspaces", struct{}{})
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range list.(deletedWorkspacesResponse).Workspaces {
			if d.TenantID == tenantID {
				return &d
			}
		}
		return nil
	}
	if d := found(); d == nil || !d.OnHold || d.HoldReason != "Court order" || d.Status != "deleted" {
		t.Fatalf("deleted workspace = %+v", d)
	}
	if _, err := call(operator, "platformRestoreTenant", one); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if d := found(); d != nil {
		t.Fatalf("a restored workspace is still listed: %+v", d)
	}
	if row := summaryOf(); row["is_active"] != true {
		t.Fatalf("restored tenant = %v", row)
	}
	if _, err := call(operator, "platformRestoreTenant", one); !apperr.IsNotFound(err) {
		t.Fatalf("second restore: %v", err)
	}
}
