//go:build integration

package platformadmin

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestPlatformAccessRows(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantIDs := []string{uuid.NewString(), uuid.NewString()}
	for _, id := range tenantIDs {
		if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Access read test')`, id); err != nil {
			t.Fatal(err)
		}
	}
	roleIDs := []string{uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()}
	userID := uuid.NewString()
	assignmentIDs := []string{uuid.NewString(), uuid.NewString()}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM user_roles WHERE id = ANY($1)`, assignmentIDs)
		_, _ = admin.Exec(context.Background(), `DELETE FROM workspace_members WHERE id = $1`, userID)
		_, _ = admin.Exec(context.Background(), `DELETE FROM roles WHERE id = ANY($1)`, roleIDs)
		_, _ = admin.Exec(context.Background(), `DELETE FROM tenants WHERE id::text = ANY($1)`, tenantIDs)
	})
	baseTime := time.Now().UTC().Add(time.Hour)
	for i, id := range roleIDs {
		var tenantID any = tenantIDs[0]
		if i == 1 {
			tenantID = tenantIDs[1]
		} else if i == 2 {
			tenantID = nil
		}
		var deletedAt any
		if i == 3 {
			deletedAt = baseTime
		}
		if _, err := admin.Exec(ctx, `INSERT INTO roles (id, name, tenant_id, created_at, deleted_at) VALUES ($1, 'Access read test', $2, $3, $4)`, id, tenantID, baseTime.Add(time.Duration(i)*time.Minute), deletedAt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := admin.Exec(ctx, `INSERT INTO workspace_members (id, email, password_hash) VALUES ($1, $2, 'not-a-login-hash')`, userID, userID+"@example.test"); err != nil {
		t.Fatal(err)
	}
	for i, id := range assignmentIDs {
		var tenantID any
		roleID := roleIDs[2]
		roleType := "platform_admin"
		if i == 1 {
			tenantID = tenantIDs[1]
			roleID = roleIDs[1]
			roleType = "cashier"
		}
		if _, err := admin.Exec(ctx, `INSERT INTO user_roles (id, member_id, role_id, tenant_id, role_type, created_at) VALUES ($1, $2, $3, $4, $5, $6)`, id, userID, roleID, tenantID, roleType, baseTime.Add(time.Duration(10+i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, testutil.OpenIntegrationRLSDBPool(t, ctx), nil, nil, nil)
	call := func(scope tenant.Scope, request accessRowsRequest) ([]map[string]any, error) {
		raw, _ := json.Marshal(request)
		result, err := reg.Dispatch(tenant.WithScope(ctx, scope), "getPlatformAccessRows", raw)
		if err != nil {
			return nil, err
		}
		return result.([]map[string]any), nil
	}
	operator := tenant.Scope{UserID: "operator-1", Role: "platform_admin"}
	for _, entity := range []string{"Role", "UserRole"} {
		if _, err := call(tenant.Scope{TenantID: tenantIDs[0], UserID: "user-1", Role: "tenant_admin"}, accessRowsRequest{Entity: entity}); !apperr.IsForbidden(err) {
			t.Fatalf("tenant admin read %s: %v", entity, err)
		}
	}
	rows, err := call(operator, accessRowsRequest{Entity: "Role", Limit: 2})
	if err != nil || len(rows) != 2 || rows[0]["id"] != roleIDs[2] || rows[1]["id"] != roleIDs[1] {
		t.Fatalf("global bounded role read: %v, %v", rows, err)
	}
	operator.TenantID = tenantIDs[0]
	rows, err = call(operator, accessRowsRequest{Entity: "Role", Limit: 2})
	if err != nil || len(rows) != 2 || rows[0]["id"] != roleIDs[2] || rows[1]["id"] != roleIDs[0] {
		t.Fatalf("tenant roles and global defaults: %v, %v", rows, err)
	}
	rows, err = call(operator, accessRowsRequest{Entity: "UserRole", Limit: 1})
	if err != nil || len(rows) != 1 || rows[0]["id"] != assignmentIDs[0] {
		t.Fatalf("global assignment missing or another tenant assignment leaked: %v, %v", rows, err)
	}
	for _, request := range []accessRowsRequest{{Entity: "Invoice"}, {Entity: "Role", Limit: 501}} {
		if _, err := call(operator, request); err == nil {
			t.Fatalf("unsupported read accepted: %#v", request)
		}
	}
}
