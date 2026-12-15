//go:build integration

package app

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A self-signup account (setup_admin, no tenant yet) may enter only the
// workspace it created: never an operator-provisioned tenant, which has no
// members either.
func TestSetupAdminMayEnterOnlyTheTenantItCreated(t *testing.T) {
	testutil.RequireIntegrationDB(t)
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	signup, operator := uuid.NewString(), uuid.NewString()
	own, orphan := uuid.NewString(), uuid.NewString()
	for tenantID, creator := range map[string]string{own: signup, orphan: operator} {
		testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, uuid.NewString(), "Setup guard", "Setup guard")
		if _, err := pool.Exec(ctx, `UPDATE tenants SET created_by_id = $2 WHERE id = $1`, tenantID, creator); err != nil {
			t.Fatal(err)
		}
	}
	check := setupAdminCreatedTenant(pool)
	for _, tc := range []struct {
		name, tenantID, userID string
		want                   bool
	}{
		{"own workspace", own, signup, true},
		{"operator-provisioned memberless tenant", orphan, signup, false},
		{"unknown tenant", uuid.NewString(), signup, false},
	} {
		got, err := check(ctx, tc.tenantID, tc.userID)
		if err != nil || got != tc.want {
			t.Fatalf("%s: got %v, %v; want %v", tc.name, got, err, tc.want)
		}
	}
}
