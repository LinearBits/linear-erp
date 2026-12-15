package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Half past midnight in Cairo on 3 March is still 2 March in UTC: an
// enrolment started then is started on the 3rd.
func TestToday_IsTheCompanysCalendarDate(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": "Africa/Cairo"})
	repo.Seed("Company", map[string]any{"id": "c-utc", "tenant_id": "t1"})
	svc := New(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:  crud.NewCRUDPort(repo),
		Clock: pluginkit.FixedClock{Fixed: time.Date(2030, 3, 2, 22, 30, 0, 0, time.UTC)},
	}))

	for company, want := range map[string]string{"c1": "2030-03-03", "c-utc": "2030-03-02"} {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: company})
		if got := svc.today(ctx).Format(time.DateOnly); got != want {
			t.Errorf("today for company %s = %s, want %s", company, got, want)
		}
	}
}
