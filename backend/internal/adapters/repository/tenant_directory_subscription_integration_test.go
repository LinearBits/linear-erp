//go:build integration

package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	entityrepo "github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The subscription gate reads the tenant's own row under its tenant scope, as
// the server's RLS-bound role.
func TestTenantDirectoryReadsSubscription(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID := uuid.NewString()
	if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name, subscription_status) VALUES ($1, 'subscription gate test', 'canceled')`, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID) })

	dir := entityrepo.NewTenantDirectory(dbgen.New(testutil.OpenIntegrationRLSDBPool(t, ctx)))
	status, system, found, err := dir.TenantSubscription(tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID}), tenantID)
	if err != nil || !found || system || status != "canceled" {
		t.Fatalf("tenant = %q system=%v found=%v err=%v", status, system, found, err)
	}
	_, system, found, err = dir.TenantSubscription(tenant.WithScope(ctx, tenant.Scope{TenantID: tenant.SystemTenantID}), tenant.SystemTenantID)
	if err != nil || !found || !system {
		t.Fatalf("system tenant: system=%v found=%v err=%v", system, found, err)
	}
	if _, _, found, err := dir.TenantSubscription(ctx, uuid.NewString()); err != nil || found {
		t.Fatalf("unknown tenant: found=%v err=%v", found, err)
	}
}
