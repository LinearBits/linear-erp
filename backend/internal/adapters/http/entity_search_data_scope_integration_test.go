//go:build integration

package http_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// A sales rep sees the sales orders it created (the built-in data scope of the
// role). Three of the eight orders matching a search are its own, and they are
// the oldest. The search ran over everyone's orders and the handler dropped
// the others from a page already cut, so the rep got the newest matches of
// its colleagues filtered down to nothing, and a total of that page.
func TestEntitySearchPageIsCutInsideTheCallersDataScopeIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := newEntityRolesIT(ctx, t)
	f.exec(ctx, t,
		`INSERT INTO sales_orders (id, tenant_id, company_id, order_number, status, created_by, created_at)
		 SELECT gen_random_uuid()::text, $1, $2, 'SO-SCOPE-' || n, 'pending',
		        CASE WHEN n <= 3 THEN 'it-user' ELSE 'another-user' END, now() - make_interval(hours => 10 - n)
		 FROM generate_series(1, 8) AS n`,
		f.tenantID, f.companyID)
	search := func(page, size int) map[string]any {
		return map[string]any{"q": "SO-SCOPE", "search_fields": []string{"order_number"}, "page": page, "size": size}
	}
	numbers := func(rows []map[string]any) []any {
		out := make([]any, len(rows))
		for i, row := range rows {
			out[i] = row["order_number"]
		}
		return out
	}

	rep := tenant.Scope{UserID: "it-user", Role: "sales_rep"}
	for _, tc := range []struct {
		page, size int
		want       []string
	}{
		{1, 3, []string{"SO-SCOPE-3", "SO-SCOPE-2", "SO-SCOPE-1"}},
		{1, 2, []string{"SO-SCOPE-3", "SO-SCOPE-2"}},
		{2, 2, []string{"SO-SCOPE-1"}},
	} {
		rows, total := f.page(t, rep, "/SalesOrder/search", search(tc.page, tc.size))
		got := numbers(rows)
		if len(got) != len(tc.want) || total != 3 {
			t.Fatalf("page %d of %d: a sales rep got %v (total %d), want its own %v (total 3)", tc.page, tc.size, got, total, tc.want)
		}
		for i, want := range tc.want {
			if got[i] != want {
				t.Fatalf("page %d of %d: a sales rep got %v, want its own %v", tc.page, tc.size, got, tc.want)
			}
		}
	}

	// A manager sees the company's orders: the page is everyone's newest.
	rows, total := f.page(t, tenant.Scope{UserID: "it-manager", Role: "manager"}, "/SalesOrder/search", search(1, 3))
	if got := numbers(rows); len(got) != 3 || got[0] != "SO-SCOPE-8" || total != 8 {
		t.Fatalf("a manager got %v (total %d), want the newest three of all eight", got, total)
	}
}

// Payslips are self-service: without payroll access a user sees its own, and
// a user with no employee record has none. The filter that stands for "no
// employee" held a NUL byte, which Postgres refuses, so the list failed
// instead of coming back empty; a search, once scoped in the query, would have
// failed the same way. No built-in role holds payslip:view without payroll
// access (a custom role can), so the service is asked as the handler asks it.
func TestPayslipsOfAUserWithoutAnEmployeeRecordComeBackEmptyIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	caller := tenant.WithScope(ctx, tenant.Scope{TenantID: uuid.NewString(), CompanyID: uuid.NewString(), UserID: "it-user", Role: "cashier"})
	svc := crud.NewCRUDService(crud.EntityConfig{EntityName: "Payslip", Module: "hr"},
		crud.NewCRUDPort(repository.NewPostgresEntityRepository(db)), nil, nil, outbox.NewPostgresOutbox(db), typedrepo.NewTxManager(db))

	own := authztest.RealAuthorizationPort().ApplyDataScopeToFilters(caller, "Payslip", map[string]any{})
	if _, scoped := own["employee_id"]; !scoped {
		t.Fatalf("a cashier's payslip filters are %v, want its own employee's", own)
	}
	if rows, _, err := svc.List(caller, own, 10, 0); err != nil || len(rows) != 0 {
		t.Fatalf("list: %d payslip(s), err %v, want none and no error", len(rows), err)
	}
	if rows, total, err := svc.SearchPage(caller, "draft", 10, 0); err != nil || len(rows) != 0 || total != 0 {
		t.Fatalf("search: %d payslip(s) (total %d), err %v, want none and no error", len(rows), total, err)
	}
}
