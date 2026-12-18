package service

import (
	"context"
	"testing"

	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type stubPOSOps struct {
	reqs []plugincaps.AdjustRegisterCashOpsRequest
}

func (s *stubPOSOps) AdjustRegisterCash(_ context.Context, req plugincaps.AdjustRegisterCashOpsRequest) (any, error) {
	s.reqs = append(s.reqs, req)
	return map[string]any{"id": "mov-1"}, nil
}

func TestMarkCommissionEntriesPaid_CashAdjustsPOSDrawer(t *testing.T) {
	f := newFakeCRUD()
	f.rows["Employee"] = employees()
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{scopedEntry("e1", "sale", "approved", 42.5, nil)}
	posFake := &stubPOSOps{}
	svc := actionService(f, &fakeFinance{}, true)
	svc.posOps = posFake
	ctx := scopedCtx("mgr")

	if _, err := svc.MarkCommissionEntriesPaid(ctx, MarkCommissionEntriesPaidInput{
		IDs: []string{"e1"}, PaymentMethod: "cash", RegisterID: "reg-1",
	}); err == nil {
		t.Fatal("expected validation error when register_id is set without session_id")
	}

	res, err := svc.MarkCommissionEntriesPaid(ctx, MarkCommissionEntriesPaidInput{
		IDs: []string{"e1"}, PaymentMethod: "cash", Reference: "PAY-1", RegisterID: "reg-1", SessionID: "sess-1",
	})
	if err != nil || res.Succeeded != 1 || res.Failed != 0 {
		t.Fatalf("res=%+v err=%v, want 1 succeeded", res, err)
	}
	if len(posFake.reqs) != 1 {
		t.Fatalf("drawer requests = %d, want 1", len(posFake.reqs))
	}
	req := posFake.reqs[0]
	if req.Type != "commission_payout" || req.Amount != 42.5 || req.RegisterID != "reg-1" || req.SessionID != "sess-1" || req.IdempotencyKey != "commission-payout-cash:e1" {
		t.Fatalf("unexpected drawer request: %+v", req)
	}
}
