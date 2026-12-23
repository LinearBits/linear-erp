//go:build integration

package app

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type expiredFor map[string]bool // company

func (e expiredFor) ExpireQuotations(ctx context.Context, ids []string) (int, error) {
	e[tenant.FromContext(ctx).CompanyID] = true
	return len(ids), nil
}

// A company that switched an app off, or has it on where the workspace does
// not, is asked as itself by the jobs, as it is by every request.
func TestJobsAskWhetherTheCompanyHasTheApp(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
	}
	turn := func(tenantID string, companyID any, on bool) {
		t.Helper()
		exec(`INSERT INTO tenant_modules (id, tenant_id, company_id, module_id, module_code, enabled, status, created_at, updated_at)
			SELECT gen_random_uuid(), $1::uuid, $2, id, code, $3, 'active', now(), now() FROM modules WHERE code = 'sales' AND deleted_at IS NULL`, tenantID, companyID, on)
	}
	tenantID, follows, off := uuid.NewString(), uuid.NewString(), uuid.NewString()
	offTenant, on := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, follows, "app switches", "Follows the workspace")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, offTenant, on, "app off", "Has it on")
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Switched it off', 'USD')`, off, tenantID)
	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	host, reader, err := BootstrapPluginHostForTest(pool)
	if err != nil {
		t.Fatal(err)
	}
	turn(tenantID, nil, true)
	turn(tenantID, off, false)
	turn(offTenant, nil, false)
	turn(offTenant, on, true)
	for company, owner := range map[string]string{follows: tenantID, off: tenantID, on: offTenant} {
		exec(`INSERT INTO quotations (id, tenant_id, company_id, quotation_number, status, valid_until)
			VALUES (gen_random_uuid(), $1, $2, 'Q-' || left($2, 8), 'sent', now() - interval '30 days')`, owner, company)
	}

	expired := expiredFor{}
	job := salesservice.NewQuotationExpiryJob(pool, expired, func(ctx context.Context, tenantID, pluginID string) bool {
		on, err := host.IsEnabled(ctx, reader, tenantID, pluginID)
		return err == nil && on
	})
	if _, err := job.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if !expired[follows] || expired[off] || !expired[on] {
		t.Fatalf("ran for the company that follows its workspace: %t, that switched the app off: %t, that has it on: %t",
			expired[follows], expired[off], expired[on])
	}
}
