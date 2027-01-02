package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type settlementRunReads struct {
	plugincaps.CRUDPort
	gets    int
	batches []int
	readErr error
}

func (r *settlementRunReads) Get(ctx context.Context, entity, id string) (map[string]any, error) {
	r.gets++
	return r.CRUDPort.Get(ctx, entity, id)
}

func (r *settlementRunReads) ListData(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	r.batches = append(r.batches, len(filters["id"].(map[string]any)["$in"].([]string)))
	if r.readErr != nil {
		return nil, r.readErr
	}
	return r.CRUDPort.ListData(ctx, entity, filters, limit, offset)
}

func settlementItem(id, runID, status string) map[string]any {
	return map[string]any{
		"id": id, "tenant_id": "t1", "company_id": "c1",
		"source_type": types.PayItemSourceSettlement, "source_id": "settlement",
		"status": status, "paid_in_run_id": runID, "payslip_id": "slip-" + id,
	}
}

func TestSettlementPaidByBatchesRunsInFirstItemOrder(t *testing.T) {
	t.Parallel()
	scope := tenant.Scope{TenantID: "t1", CompanyID: "c1"}
	ctx := tenant.WithScope(t.Context(), scope)
	repo := testutil.NewMockEntityRepository()
	const count = pagination.InternalScanBatch + 1
	want := make([]types.SettlementRun, count)
	for i := range count {
		itemID := fmt.Sprintf("item-%04d", i)
		runID := fmt.Sprintf("run-%04d", count-i)
		repo.Seed(types.EntityPayrollPayItem, settlementItem(itemID, runID, types.PayItemInRun))
		repo.Seed(types.EntityPayrollRun, map[string]any{
			"id": runID, "tenant_id": "t1", "company_id": "c1",
			"status": "paid", "run_number": "number-" + runID,
		})
		want[i] = types.SettlementRun{ID: runID, RunNumber: "number-" + runID, Status: "paid", PayslipID: "slip-" + itemID}
	}
	repo.Seed(types.EntityPayrollPayItem,
		settlementItem("later", want[0].ID, types.PayItemInRun),
		settlementItem("waiting", "unpaid", types.PayItemApproved),
		settlementItem("empty", "", types.PayItemCancelled),
	)
	reads := &settlementRunReads{CRUDPort: crud.NewCRUDPort(repo)}
	port := &payrollRunPort{crud: reads}
	out := &types.Settlement{ID: "settlement"}
	if err := port.settlementPaidBy(ctx, scope, out); err != nil {
		t.Fatal(err)
	}
	if reads.gets != 0 || !slices.Equal(reads.batches, []int{pagination.InternalScanBatch, 1}) {
		t.Fatalf("run gets = %d, batches = %v", reads.gets, reads.batches)
	}
	if out.Waiting != 1 || !slices.Equal(out.Runs, want) {
		t.Fatalf("waiting = %d, got %d runs, want %d in first-item order", out.Waiting, len(out.Runs), len(want))
	}
}

func TestSettlementPaidByMissingRunAndReadFailures(t *testing.T) {
	t.Parallel()
	scope := tenant.Scope{TenantID: "t1", CompanyID: "c1"}
	ctx := tenant.WithScope(t.Context(), scope)
	repo := testutil.NewMockEntityRepository()
	reads := &settlementRunReads{CRUDPort: crud.NewCRUDPort(repo)}
	port := &payrollRunPort{crud: reads}
	out := &types.Settlement{ID: "settlement"}
	repo.Seed(types.EntityPayrollPayItem, settlementItem("waiting", "", types.PayItemApproved))
	if err := port.settlementPaidBy(ctx, scope, out); err != nil || out.Waiting != 1 || len(reads.batches) != 0 {
		t.Fatalf("unpaid settlement: waiting=%d, batches=%v, error=%v", out.Waiting, reads.batches, err)
	}
	repo.Seed(types.EntityPayrollPayItem, settlementItem("item", "run", types.PayItemInRun))
	repo.Seed(types.EntityPayrollRun, map[string]any{"id": "run", "tenant_id": "t1", "company_id": "c2"})
	if err := port.settlementPaidBy(ctx, scope, out); !apperr.IsNotFound(err) || len(out.Runs) != 0 {
		t.Fatalf("out-of-company run: runs=%v, error=%v", out.Runs, err)
	}
	reads.readErr = errors.New("payroll read failed")
	if err := port.settlementPaidBy(ctx, scope, out); !errors.Is(err, reads.readErr) {
		t.Fatalf("payroll lookup error = %v", err)
	}
}
