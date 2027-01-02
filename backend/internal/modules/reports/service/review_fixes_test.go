package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type fixedTestClock time.Time

func (c fixedTestClock) Now(context.Context) time.Time { return time.Time(c) }

func TestGetBalanceSheet_FiscalYearStartUsesCompanyTimezoneDay(t *testing.T) {
	repo := newMockRepo()
	repo.seed("Company", map[string]any{
		"id":                "company-test",
		"fiscal_year_start": 7,
		"timezone":          "Pacific/Kiritimati", // UTC+14
	})
	stub := &ledgerArgsStub{byWindow: map[string][]plugincaps.FinanceLedgerAggregateRow{
		"..2026-07-01": {
			agg("1000", "asset", "cash", 500, 0),
			agg("4000", "revenue", "sales_revenue", 0, 500),
		},
		"2026-07-01..2026-07-01": {
			agg("1000", "asset", "cash", 500, 0),
			agg("4000", "revenue", "sales_revenue", 0, 500),
		},
	}}
	deps := reportsTestDeps(repo)
	deps.Clock = fixedTestClock(time.Date(2026, 6, 30, 15, 0, 0, 0, time.UTC)) // 2026-07-01T05:00+14:00 in Kiritimati
	svc := NewService(deps).(*DefaultReportService)
	svc.financeLookup = stub

	bs, err := svc.GetBalanceSheet(testCtx(), defaultParams())
	if err != nil {
		t.Fatalf("GetBalanceSheet: %v", err)
	}
	if bs.FiscalYearStart != "2026-07-01" {
		t.Fatalf("FiscalYearStart = %q, want 2026-07-01 (company day in UTC+14, not UTC 2025-07-01)", bs.FiscalYearStart)
	}
}

func TestGetTransactionReport_UsesCompanyTimezoneDayWindow(t *testing.T) {
	repo := newMockRepo()
	repo.seed("Company", map[string]any{
		"id":       "company-test",
		"timezone": "Pacific/Kiritimati", // UTC+14
	})
	repo.seed("JournalEntry",
		map[string]any{"id": "j-in", "tenant_id": "tenant-test", "company_id": "company-test", "status": "posted", "journal_date": "2026-03-01"},
		map[string]any{"id": "j-out", "tenant_id": "tenant-test", "company_id": "company-test", "status": "posted", "journal_date": "2026-03-02"},
	)
	repo.seed(
		"TransactionLedger",
		// 2026-02-28 23:00Z == 2026-03-01 13:00 in Pacific/Kiritimati (in window)
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"id": "tl-in", "journal_id": "j-in", "account_id": "acc-1", "debit": 100.0, "transaction_date": "2026-02-28T23:00:00Z",
		})),
		// 2026-03-01 23:00Z == 2026-03-02 13:00 in Pacific/Kiritimati (outside window)
		testutil.NewTransactionLedger(testutil.WithFields(map[string]any{
			"id": "tl-out", "journal_id": "j-out", "account_id": "acc-1", "debit": 50.0, "transaction_date": "2026-03-01T23:00:00Z",
		})),
	)

	svc := NewService(reportsTestDeps(repo))
	req := defaultParams()
	req.DateFrom, req.DateTo = "2026-03-01", "2026-03-01"
	res, err := svc.GetTransactionReport(testCtx(), req)
	if err != nil {
		t.Fatalf("GetTransactionReport: %v", err)
	}
	if res.Total != 1 || len(res.Rows) != 1 || res.Rows[0]["journal_id"] != "j-in" {
		t.Fatalf("Total=%d rows=%v, want 1 row for j-in in Kiritimati local calendar day", res.Total, res.Rows)
	}
}

func TestCompanyRequiredReports_RejectEmptyCompanyID(t *testing.T) {
	svc := NewService(reportsTestDeps(newMockRepo())).(*DefaultReportService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-test", UserID: "u-1", Role: "tenant_admin",
	})
	assertRejected := func(name string, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: expected error for missing company_id", name)
		}
		status := apperr.HTTPStatus(err)
		if status != 400 && status != 422 {
			t.Fatalf("%s: err = %v (status %d), want 400 or 422", name, err, status)
		}
	}

	_, err := svc.GetTransactionReport(ctx, types.ReportRequest{TenantID: "tenant-test"})
	assertRejected("GetTransactionReport", err)
	_, err = svc.GetVendorScorecards(ctx, VendorScorecardRequest{TenantID: "tenant-test"})
	assertRejected("GetVendorScorecards", err)
	_, err = svc.GetLedgerAnomalies(ctx, LedgerReviewRequest{TenantID: "tenant-test"})
	assertRejected("GetLedgerAnomalies", err)
	_, err = svc.GetOrderPromising(ctx, OrderPromisingRequest{TenantID: "tenant-test"})
	assertRejected("GetOrderPromising", err)
}
