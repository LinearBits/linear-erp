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

func TestMyTrainingEmployee_ScopeEmployeeIDFallback(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee",
		map[string]any{"id": "emp-linked", "tenant_id": "t1", "company_id": "c1"},
		map[string]any{"id": "emp-other-user", "tenant_id": "t1", "company_id": "c1", "user_id": "u-other"},
		map[string]any{"id": "emp-other-co", "tenant_id": "t1", "company_id": "c2"},
	)
	svc := New(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}))

	for _, tc := range []struct {
		name  string
		scope tenant.Scope
		want  string
	}{
		{"own unlinked-user_id employee via scope.EmployeeID", tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", EmployeeID: "emp-linked"}, "emp-linked"},
		{"rejects another user's employee", tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", EmployeeID: "emp-other-user"}, ""},
		{"rejects another company's employee", tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", EmployeeID: "emp-other-co"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := svc.myTrainingEmployee(tenant.WithScope(context.Background(), tc.scope))
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if got != tc.want {
				t.Fatalf("myTrainingEmployee = %q, want %q", got, tc.want)
			}
		})
	}
}
