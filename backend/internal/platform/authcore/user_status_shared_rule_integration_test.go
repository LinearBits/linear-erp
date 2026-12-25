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

// The per-request check applies the rule sign-in applies
// (identity.AccountUsable): a switched-off account, or one in a status other
// than active, is refused even when its status reads "active" or was never
// listed as a refusal.
func TestUserStatusCheckerAppliesTheSharedAccountRule(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID := uuid.NewString()
	on, off, pending := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'shared rule test')`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `
		INSERT INTO workspace_members (id, tenant_id, email, password_hash, status, is_active) VALUES
			($1::uuid, $4, $1 || '@example.com', 'x', 'active', true),
			($2::uuid, $4, $2 || '@example.com', 'x', 'active', false),
			($3::uuid, $4, $3 || '@example.com', 'x', 'pending', true)`, on, off, pending, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = admin.Exec(bg, `DELETE FROM workspace_members WHERE id = ANY($1::uuid[])`, []string{on, off, pending})
		_, _ = admin.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	checker := authcore.NewDBUserStatusChecker(authcore.NewPoolDBTX(testutil.OpenIntegrationRLSDBPool(t, ctx)))
	for user, want := range map[string]bool{on: true, off: false, pending: false} {
		authcore.ResetUserStatusCache()
		active, err := checker.IsUserActive(ctx, user, tenantID)
		if err != nil {
			t.Fatal(err)
		}
		if active != want {
			t.Errorf("user %s: active = %v, want %v", user, active, want)
		}
	}
}
