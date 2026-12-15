package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type fakeBudgetLines struct {
	plugincaps.BudgetingPort
	lines                 []plugincaps.BudgetLineReport
	err                   error
	gotTenant, gotCompany string
	gotYear               int
}

func (f *fakeBudgetLines) BudgetLinesForYear(_ context.Context, tenantID, companyID string, fiscalYear int) ([]plugincaps.BudgetLineReport, error) {
	f.gotTenant, f.gotCompany, f.gotYear = tenantID, companyID, fiscalYear
	return f.lines, f.err
}

func budgetLineFor(id, account, accountType string, amount float64, from, to string) plugincaps.BudgetLineReport {
	start, _ := time.Parse(time.DateOnly, from)
	end, _ := time.Parse(time.DateOnly, to)
	return plugincaps.BudgetLineReport{
		ID: id, Name: id, Status: "approved", BudgetID: "b1", BudgetName: "FY", BudgetStatus: "approved",
		AccountID: account, AccountName: account, AccountType: accountType,
		Amount: amount, PeriodStart: start, PeriodEnd: end,
	}
}

// Each row reports what budgeting measured for its line; totals add up.
func TestBuildBudgetVsActual(t *testing.T) {
	stock := budgetLineFor("stock", "inv", "asset", 1000, "2026-01-01", "2026-12-31")
	stock.Actual, stock.Encumbered = 400, 250
	rent := budgetLineFor("rent", "rent", "expense", 600, "2026-01-01", "2026-03-31")
	rent.Actual = 650
	resp := buildBudgetVsActual(2026, []plugincaps.BudgetLineReport{stock, rent})
	if resp.FiscalYear != 2026 || len(resp.Rows) != 2 {
		t.Fatalf("resp = %+v", resp)
	}
	s, r := resp.Rows[0], resp.Rows[1]
	if s.LineID != "stock" || s.Actual != 400 || s.Encumbered != 250 || s.Variance != 600 || s.Available != 350 ||
		s.PeriodStart != "2026-01-01" || s.PeriodEnd != "2026-12-31" {
		t.Fatalf("stock row = %+v", s)
	}
	if r.Actual != 650 || r.Variance != -50 || r.Available != -50 {
		t.Fatalf("rent row = %+v", r)
	}
	if resp.TotalBudgeted != 1600 || resp.TotalActual != 1050 || resp.TotalEncumbered != 250 || resp.TotalVariance != 550 {
		t.Fatalf("totals = %+v", resp)
	}
	if empty := buildBudgetVsActual(2026, nil); empty.Rows == nil || len(empty.Rows) != 0 {
		t.Fatalf("no lines = %+v", empty)
	}
}

func TestGetBudgetVsActual_ReportsTheBudgetingMeasure(t *testing.T) {
	svc := serviceWithLedger(newMockRepo(), &ledgerArgsStub{})
	line := budgetLineFor("bl-h1", "exp", "expense", 1000, "2026-01-01", "2026-06-30")
	line.Actual = 400
	budgets := &fakeBudgetLines{lines: []plugincaps.BudgetLineReport{line}}
	svc.(*DefaultReportService).deps.Registry.Register(plugincaps.CapBudgeting, budgets)

	resp, err := svc.GetBudgetVsActual(testCtx(), types.BudgetVsActualRequest{ReportRequest: defaultParams(), FiscalYear: 2026})
	if err != nil {
		t.Fatal(err)
	}
	if budgets.gotTenant != "tenant-test" || budgets.gotCompany != "company-test" || budgets.gotYear != 2026 {
		t.Fatalf("lines asked for %s/%s/%d", budgets.gotTenant, budgets.gotCompany, budgets.gotYear)
	}
	if len(resp.Rows) != 1 || resp.Rows[0].Actual != 400 || resp.Rows[0].Variance != 600 || resp.TotalBudgeted != 1000 {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestGetBudgetVsActual_RejectsBadFiscalYear(t *testing.T) {
	svc := serviceWithLedger(newMockRepo(), &ledgerArgsStub{})
	for _, year := range []int{-1, 999, 10000} {
		if _, err := svc.GetBudgetVsActual(testCtx(), types.BudgetVsActualRequest{ReportRequest: defaultParams(), FiscalYear: year}); err == nil {
			t.Errorf("fiscal year %d accepted", year)
		}
	}
}
