package payroll

import (
	"context"
	"strings"
	"testing"
	"time"

	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A reversal nobody dated is posted today, but never before the accrual it
// mirrors: a run is approved ahead of its pay date, the date its accrual is
// posted on, and a reversal dated earlier would leave payroll cost negative in
// the ledger until then. Its note names the person, not their user id.
func TestReversePayrollRunDefaultDateAndNote(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"})
	today := time.Now().UTC().Format(time.DateOnly)
	for _, tc := range []struct {
		name, payDate, want string
	}{
		{"pay date ahead: the accrual's date", "2099-12-31", "2099-12-31"},
		{"pay date passed: today", "2020-01-31", today},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock, finance, port := newPayrollPortFixture(t, "calculated",
				map[string]any{"id": "slip-1", "status": "draft", "gross_pay": 5000.0, "total_deductions": 250.0, "tax_amount": 400.0, "net_pay": 4350.0},
			)
			mock.Seed("PayrollRun", map[string]any{
				"id": "run-1", "tenant_id": "t1", "company_id": "c1", "status": "calculated", "created_by_id": "runner-1",
				"run_number": "PR-1", "pay_date": tc.payDate, "total_net": 4350.0, "currency": "USD",
			})
			mock.Seed("Employee", map[string]any{"id": "emp-9", "tenant_id": "t1", "company_id": "c1", "user_id": "approver-1", "full_name": "Laila Nabil"})
			if _, err := port.ApprovePayrollRun(ctx, payrolltypes.PayrollRunRequest{PayrollRunID: "run-1"}); err != nil {
				t.Fatal(err)
			}
			if _, err := port.ReversePayrollRun(ctx, payrolltypes.ReversePayrollRunRequest{PayrollRunID: "run-1", Reason: "wrong allowance"}); err != nil {
				t.Fatal(err)
			}
			accrual, reversal := finance.requests[0], finance.requests[1]
			if got := reversal.Date.Format(time.DateOnly); got != tc.want {
				t.Fatalf("reversal dated %s, want %s (accrual dated %s)", got, tc.want, accrual.Date.Format(time.DateOnly))
			}
			if reversal.Date.Before(accrual.Date) {
				t.Fatalf("reversal %s precedes its accrual %s", reversal.Date, accrual.Date)
			}
			run, _ := mock.Get(ctx, "PayrollRun", "run-1")
			notes, _ := run["notes"].(string)
			if !strings.Contains(notes, "by Laila Nabil: wrong allowance") || strings.Contains(notes, "approver-1") {
				t.Fatalf("reversal note = %q", notes)
			}
		})
	}
}
