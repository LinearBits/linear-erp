//go:build integration

package authcore_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestRolePolicyLoader_SystemRoleIgnoresCustomRoles: a custom role is stored
// with base_role_type = its base role. Its data scope, field permissions and
// restrictions belong to its holders only; the by-type lookup used for a plain
// system role must not pick it up.
func TestRolePolicyLoader_SystemRoleIgnoresCustomRoles(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID, customRoleID := uuid.NewString(), uuid.NewString()
	if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'role policy test')`, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = admin.Exec(bg, `DELETE FROM roles WHERE tenant_id = $1`, tenantID)
		_, _ = admin.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	if _, err := admin.Exec(ctx,
		`INSERT INTO roles (id, tenant_id, name, base_role_type, is_system_role, data_scope, restrictions)
		 VALUES ($1, $2, 'Regional rep', 'sales_rep', false, '{"type":"all"}', '{"deny":{"customer":["delete"]}}')`,
		customRoleID, tenantID,
	); err != nil {
		t.Fatal(err)
	}

	loader := authcore.NewRolePolicyLoader(authcore.NewPoolDBTX(testutil.OpenIntegrationRLSDBPool(t, ctx)))

	custom, err := loader.LoadRolePolicy(ctx, customRoleID, "sales_rep", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if custom.DataScope["type"] != "all" || len(custom.Restrictions) == 0 {
		t.Fatalf("the custom role's own policy was not loaded: %+v", custom)
	}

	plain, err := loader.LoadRolePolicy(ctx, "", "sales_rep", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(plain.DataScope) != 0 || len(plain.Restrictions) != 0 || len(plain.FieldPermissions) != 0 {
		t.Fatalf("a plain sales_rep got a custom role's policy: %+v", plain)
	}
}
