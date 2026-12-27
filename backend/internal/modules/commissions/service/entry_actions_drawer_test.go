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

// A drawer that pays commission and takes some back gives out what the journals
// of the payout take out of cash.
func TestACashPayoutWithCommissionTakenBackMovesWhatTheBooksShow(t *testing.T) {
	approved := map[string]any{"approved_at": "2026-09-24T10:00:00Z"}
	f := newFakeCRUD()
	f.rows["Employee"] = employees()
	f.rows[commissionstypes.EntityCommissionEntry] = []map[string]any{
		scopedEntry("sale", "sale", "approved", 100, approved),
		scopedEntry("back", "return_clawback", "approved", -12.5, approved),
		scopedEntry("adj", "manual", "approved", -5, approved),
	}
	finance, drawer := &fakeFinance{}, &stubPOSOps{}
	svc := actionService(f, finance, true)
	svc.posOps = drawer

	out, err := svc.MarkCommissionEntriesPaid(scopedCtx("mgr"), MarkCommissionEntriesPaidInput{
		IDs: []string{"sale", "back", "adj"}, PaymentMethod: "cash", RegisterID: "reg-1", SessionID: "sess-1",
	})
	if err != nil || out.Succeeded != 3 {
		t.Fatalf("payout = %+v, %v", out, err)
	}
	var given, booked float64
	for i, want := range []struct {
		entry, kind string
		amount      float64
	}{{"sale", "commission_payout", 100}, {"back", "pay_in", 12.5}, {"adj", "pay_in", 5}} {
		req := drawer.reqs[i]
		if req.ReferenceID != want.entry || req.Type != want.kind || req.Amount != want.amount || req.ReferenceType != "commission_payout" {
			t.Fatalf("movement %d = %+v, want %+v", i, req, want)
		}
		if req.Type == "pay_in" {
			given -= req.Amount
		} else {
			given += req.Amount
		}
	}
	for _, journal := range finance.posted {
		for _, line := range journal.Lines {
			if line.AccountID == acctPOSCash {
				booked += line.Credit - line.Debit
			}
		}
	}
	if given != 82.5 || given != booked {
		t.Fatalf("the drawer gives %v and the books take %v out of cash, want 82.5", given, booked)
	}
}
