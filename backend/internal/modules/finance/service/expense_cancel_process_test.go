package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process/processtest"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Cancelling a pending expense closed its approval request and left the
// approval.route run that waited for the decision waiting for good.
func TestCancelExpense_CancelsTheRunThatWaitedForItsApproval(t *testing.T) {
	runs := processtest.Register(t)
	mock := testutil.NewMockEntityRepository()
	svc, _, ctx := newReimburseTestService(t, mock, nil)
	run, err := process.Start(ctx, route.ApprovalRouteLogicKey, map[string]any{"entity_id": "e-pend"}, "")
	if err != nil {
		t.Fatalf("start approval run: %v", err)
	}
	rawPayload := map[string]any{"used_logic": true}
	(&route.ApprovalProcess{RunID: run.ID, WaitNodeID: run.WaitNodeID, SignalName: run.WaitSignalName}).AddTo(rawPayload)
	mock.Seed("Expense", map[string]any{"id": "e-pend", "tenant_id": "t1", "company_id": "c1", "amount": 12.0, "status": "pending", "created_by_id": "u1"})
	mock.Seed("ApprovalWorkflow", map[string]any{
		"id": "aw-1", "tenant_id": "t1", "company_id": "c1",
		"entity_type": "expense", "entity_id": "e-pend", "status": "pending", "raw_payload": rawPayload,
	})

	if _, err := svc.CancelExpense(ctx, types.CancelExpenseRequest{ExpenseID: "e-pend"}); err != nil {
		t.Fatalf("cancel expense: %v", err)
	}

	if got := runs.Status(run.ID); got != processtest.StatusCancelled {
		t.Fatalf("run status = %q, want cancelled with the request", got)
	}
	request, err := mock.Get(ctx, "ApprovalWorkflow", "aw-1")
	if err != nil {
		t.Fatal(err)
	}
	stored, _ := request["raw_payload"].(map[string]any)
	delivery, _ := stored["process_delivery"].(map[string]any)
	if request["status"] != "cancelled" || delivery["outcome"] != "cancelled" || stored["process_run_id"] != run.ID {
		t.Fatalf("request = %v, want cancelled with the run's cancellation recorded beside its link", request)
	}
}
