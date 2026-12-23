//go:build integration

package platformadmin

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/hr/identity"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The tenant list counts a tenant's live, active employees through HR
// (hr.accounts). Without HR the list still loads and counts none.
func TestPlatformTenantsCountEmployeesThroughHR(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, companyID, "Headcount Co", "Headcount Shop")
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = admin.Exec(bg, `DELETE FROM employees WHERE tenant_id = $1`, tenantID)
		_, _ = admin.Exec(bg, `DELETE FROM tax_zones WHERE tenant_id = $1`, tenantID)
		_, _ = admin.Exec(bg, `DELETE FROM companies WHERE tenant_id = $1`, tenantID)
		_, _ = admin.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	for _, e := range []struct {
		status  string
		deleted bool
	}{{"active", false}, {"active", false}, {"terminated", false}, {"active", true}} {
		var deletedAt any
		if e.deleted {
			deletedAt = time.Now()
		}
		if _, err := admin.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, employment_status, deleted_at)
			VALUES ($1, $2, $3, $4, $5)`, uuid.NewString(), tenantID, companyID, e.status, deletedAt); err != nil {
			t.Fatal(err)
		}
	}

	rls := testutil.OpenIntegrationRLSDBPool(t, ctx)
	operator := tenant.WithScope(ctx, tenant.Scope{UserID: "op-1", Role: "platform_admin"})
	employeeCount := func(capabilities pluginkit.ServiceRegistry) any {
		t.Helper()
		reg := functions.NewRegistry()
		RegisterFunctions(reg, rls, nil, capabilities, nil)
		list, err := reg.Dispatch(operator, "getPlatformTenants", []byte(`{}`))
		if err != nil {
			t.Fatalf("operator tenant list: %v", err)
		}
		for _, row := range list.([]map[string]any) {
			if row["id"] == tenantID {
				return row["employee_count"]
			}
		}
		t.Fatalf("tenant %s missing from the list", tenantID)
		return nil
	}

	withHR := pluginkit.NewServiceRegistry()
	withHR.Register(plugincaps.CapHRAccounts, identity.New(rls))
	if got := employeeCount(withHR); got != float64(2) {
		t.Fatalf("employee_count with HR = %v, want 2 (live and active only)", got)
	}
	if got := employeeCount(pluginkit.NewServiceRegistry()); got != float64(0) {
		t.Fatalf("employee_count without HR = %v, want 0", got)
	}
}
