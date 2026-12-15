package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A period moves open → closed → locked (reopen closed → open with a
// reason) only through its functions; the generic API cannot move it, and a
// closed period's dates are frozen.
func TestFiscalPeriodLifecycle(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("FiscalPeriod", map[string]any{"id": "fp", "tenant_id": "t1", "company_id": "c1", "name": "Jan",
		"start_date": "2026-01-01", "end_date": "2026-01-31", "status": "open"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	req := types.FiscalPeriodRequest{PeriodID: "fp"}

	if _, err := svc.LockFiscalPeriod(ctx, req); err == nil {
		t.Fatal("locked an open period")
	}
	closed, err := svc.CloseFiscalPeriod(ctx, req)
	if err != nil || closed["status"] != "closed" || closed["closed_by"] != "u1" {
		t.Fatalf("close = %+v, %v", closed, err)
	}
	if again, err := svc.CloseFiscalPeriod(ctx, req); err != nil || again["status"] != "closed" {
		t.Fatalf("closing twice = %+v, %v", again, err)
	}
	if _, err := svc.ReopenFiscalPeriod(ctx, req); err == nil {
		t.Fatal("reopened without a reason")
	}
	if reopened, err := svc.ReopenFiscalPeriod(ctx, types.FiscalPeriodRequest{PeriodID: "fp", Reason: "late invoice"}); err != nil || reopened["status"] != "open" {
		t.Fatalf("reopen = %+v, %v", reopened, err)
	}
	if _, err := svc.CloseFiscalPeriod(ctx, req); err != nil {
		t.Fatal(err)
	}
	if locked, err := svc.LockFiscalPeriod(ctx, req); err != nil || locked["status"] != "locked" {
		t.Fatalf("lock = %+v, %v", locked, err)
	}
	if _, err := svc.ReopenFiscalPeriod(ctx, types.FiscalPeriodRequest{PeriodID: "fp", Reason: "x"}); err == nil {
		t.Fatal("reopened a locked period")
	}

	stored, _ := mock.Get(ctx, "FiscalPeriod", "fp")
	if err := entitypolicy.PrepareGenericUpdate("FiscalPeriod", stored, map[string]any{"status": "open"}); err == nil {
		t.Fatal("the generic API reopened a period")
	}
	if err := entitypolicy.PrepareGenericUpdate("FiscalPeriod", stored, map[string]any{"end_date": "2026-02-28"}); err == nil {
		t.Fatal("the generic API moved a locked period's dates")
	}
	if err := entitypolicy.CheckGenericDelete("FiscalPeriod", stored); err == nil {
		t.Fatal("the generic API deleted a locked period")
	}
}

// A period that ends before it starts covers no date: closing it would
// protect nothing. It is refused on create and when a save moves one side.
func TestFiscalPeriodDatesMustBeInOrder(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("FiscalPeriod", map[string]any{"id": "fp", "tenant_id": "t1", "company_id": "c1", "name": "Jan",
		"start_date": "2026-01-01", "end_date": "2026-01-31", "status": "open"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	periods := svc.FiscalPeriods()

	if _, err := periods.Create(ctx, map[string]any{"name": "Typo", "start_date": "2026-02-01", "end_date": "2025-02-28", "status": "open"}); !apperr.IsBadRequest(err) {
		t.Fatalf("a period ending before it starts: err = %v, want a validation error", err)
	}
	if _, err := periods.Update(ctx, "fp", map[string]any{"end_date": "2025-01-31"}); !apperr.IsBadRequest(err) {
		t.Fatalf("moving the end before the stored start: err = %v, want a validation error", err)
	}
	if _, err := periods.Update(ctx, "fp", map[string]any{"end_date": "2026-02-28"}); err != nil {
		t.Fatalf("extending the period: %v", err)
	}
}
