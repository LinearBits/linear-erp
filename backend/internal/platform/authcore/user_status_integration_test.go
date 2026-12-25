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

// TestUserStatusChecker runs the per-request active check as the RLS-bound
// role the server uses.
func TestUserStatusChecker(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID, otherTenant := uuid.NewString(), uuid.NewString()
	userID, platformUser := uuid.NewString(), uuid.NewString()
	for _, id := range []string{tenantID, otherTenant} {
		if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'status test')`, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := admin.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, status) VALUES ($1::uuid, $2, $1 || '@example.com', 'x', 'active'), ($3::uuid, NULL, $3 || '@example.com', 'x', 'active')`, userID, tenantID, platformUser); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = admin.Exec(bg, `DELETE FROM workspace_members WHERE id = ANY($1::uuid[])`, []string{userID, platformUser})
		_, _ = admin.Exec(bg, `DELETE FROM tenants WHERE id = ANY($1::uuid[])`, []string{tenantID, otherTenant})
	})

	checker := authcore.NewDBUserStatusChecker(authcore.NewPoolDBTX(testutil.OpenIntegrationRLSDBPool(t, ctx)))
	check := func(user, tenantID string) bool {
		t.Helper()
		authcore.ResetUserStatusCache()
		active, err := checker.IsUserActive(ctx, user, tenantID)
		if err != nil {
			t.Fatal(err)
		}
		return active
	}

	if !check(userID, tenantID) {
		t.Fatal("an active tenant user is reported inactive")
	}
	if !check(platformUser, "") {
		t.Fatal("an active tenantless account is reported inactive")
	}
	if check(userID, otherTenant) {
		t.Fatal("a token for another tenant passes")
	}
	if _, err := admin.Exec(ctx, `UPDATE tenants SET deleted_at = now() WHERE id = $1`, tenantID); err != nil {
		t.Fatal(err)
	}
	if check(userID, tenantID) {
		t.Fatal("a user of a deleted tenant passes")
	}
	if _, err := admin.Exec(ctx, `UPDATE workspace_members SET status = 'suspended' WHERE id = $1`, platformUser); err != nil {
		t.Fatal(err)
	}
	if check(platformUser, "") {
		t.Fatal("a suspended account passes")
	}
}
