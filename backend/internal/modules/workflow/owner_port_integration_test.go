//go:build integration

package workflow

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// workflow.owner names the creator of a live workflow of the tenant; another
// tenant's, a deleted or an unknown workflow is not found.
func TestWorkflowOwnerPortPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Owner Tenant", "Owner Shop")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"workflows", "tax_zones", "companies"} {
			_, _ = pool.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	live, deleted := uuid.NewString(), uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO workflows (id, tenant_id, company_id, name, created_by, deleted_at)
		VALUES ($1, $3, $4, 'Live', 'user-7', NULL), ($2, $3, $4, 'Gone', 'user-8', NOW())`, live, deleted, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	port := NewWorkflowOwnerPort(pool)
	if owner, err := port.WorkflowOwner(ctx, tenantID, live); err != nil || owner != "user-7" {
		t.Fatalf("owner = %q, %v; want user-7", owner, err)
	}
	for name, args := range map[string][2]string{
		"deleted":      {tenantID, deleted},
		"other tenant": {uuid.NewString(), live},
		"unknown":      {tenantID, uuid.NewString()},
	} {
		if _, err := port.WorkflowOwner(ctx, args[0], args[1]); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("%s workflow: err %v, want no rows", name, err)
		}
	}
}
