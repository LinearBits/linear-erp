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

// An archived workspace is closed like a deactivated one: its users' tokens
// stop working on the next request.
func TestUserStatusCheckerRefusesArchivedTenant(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID, userID := uuid.NewString(), uuid.NewString()
	if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'archived status test')`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, status) VALUES ($1::uuid, $2, $1 || '@example.com', 'x', 'active')`, userID, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = admin.Exec(bg, `DELETE FROM workspace_members WHERE id = $1`, userID)
		_, _ = admin.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	checker := authcore.NewDBUserStatusChecker(authcore.NewPoolDBTX(testutil.OpenIntegrationRLSDBPool(t, ctx)))
	check := func() bool {
		t.Helper()
		authcore.ForgetTenantUserStatus(tenantID)
		active, err := checker.IsUserActive(ctx, userID, tenantID)
		if err != nil {
			t.Fatal(err)
		}
		return active
	}
	if !check() {
		t.Fatal("a user of a live tenant is reported inactive")
	}
	if _, err := admin.Exec(ctx, `UPDATE tenants SET archived = true, archived_at = now() WHERE id = $1`, tenantID); err != nil {
		t.Fatal(err)
	}
	if check() {
		t.Fatal("a user of an archived tenant passes")
	}
}
