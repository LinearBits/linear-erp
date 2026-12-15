package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// A late return's cash refund (an offline return queued while the
// force-closed session was open) is taken on that session; any other refund
// on a closed session, or one queued outside its open hours, is refused.
func TestAdjustRegisterCash_LateReturnRefundOnAForceClosedSession(t *testing.T) {
	closedAt := time.Now().UTC().Add(-time.Hour)
	f := newCloseFixture(t, map[string]any{
		"status": "force_closed", "opened_at": closedAt.Add(-8 * time.Hour), "closed_at": closedAt,
	})
	before, after := closedAt.Add(-time.Hour), closedAt.Add(time.Minute)
	refund := func(key, kind string, queuedAt *time.Time) error {
		_, err := f.svc.AdjustRegisterCash(f.ctx, plugincaps.AdjustRegisterCashOpsRequest{
			RegisterID: "reg-1", SessionID: "sess-1", Type: kind, Amount: 7, Reason: "refund",
			ReferenceType: "return", ReferenceID: key, IdempotencyKey: "return-cash:" + key, QueuedAt: queuedAt,
		})
		return err
	}
	if err := refund("ret-late", "refund", &before); err != nil {
		t.Fatalf("late return refund: %v", err)
	}
	for name, tc := range map[string]struct {
		kind     string
		queuedAt *time.Time
	}{
		"online refund":          {"refund", nil},
		"queued after the close": {"refund", &after},
		"not a refund":           {"settlement", &before},
	} {
		if err := refund("ret-"+name, tc.kind, tc.queuedAt); !apperr.IsConflict(err) && !apperr.IsClientStatus(err) {
			t.Errorf("%s: err = %v, want refused", name, err)
		}
	}
	rows, _, err := f.repo.List(f.ctx, "CashMovement", map[string]any{"session_id": "sess-1"}, 10, 0)
	if err != nil || len(rows) != 1 || rows[0]["reference_id"] != "ret-late" {
		t.Fatalf("movements = %v, err = %v", rows, err)
	}
	reg, err := f.repo.Get(f.ctx, "Register", "reg-1")
	if err != nil || reg["current_balance"] != 992.0 {
		t.Fatalf("register balance = %v, want 992 (999 less the late refund), err = %v", reg["current_balance"], err)
	}
}

// The summary of a force-closed session lists returns booked after the close
// beside the reconciliation, and leaves them and their drawer cash out of the
// session's refunds and cash out.
func TestSessionSummary_LateReturns(t *testing.T) {
	closedAt := time.Now().UTC().Add(-time.Hour)
	f := newCloseFixture(t, map[string]any{
		"status": "force_closed", "opened_at": closedAt.Add(-8 * time.Hour), "closed_at": closedAt,
		"opening_balance": 100.0, "expected_balance": 90.0,
	})
	cash := func(amount float64) map[string]any {
		return map[string]any{"refunds": []any{map[string]any{"method": "cash", "amount": amount}}}
	}
	f.repo.Seed("Return",
		map[string]any{"id": "ret-1", "return_number": "RET-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "completed",
			"total": 10.0, "raw_payload": cash(10), "return_date": closedAt.Add(-2 * time.Hour), "created_at": closedAt.Add(-2 * time.Hour)},
		map[string]any{"id": "ret-late", "return_number": "RET-2", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "completed",
			"total": 7.0, "raw_payload": cash(7), "return_date": closedAt.Add(30 * time.Minute), "created_at": closedAt.Add(30 * time.Minute)},
	)
	f.repo.Seed("CashMovement",
		map[string]any{"id": "m1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "register_id": "reg-1", "movement_type": "refund",
			"amount": 10.0, "reference_type": "return", "reference_id": "ret-1", "created_at": closedAt.Add(-2 * time.Hour)},
		map[string]any{"id": "m2", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "register_id": "reg-1", "movement_type": "refund",
			"amount": 7.0, "reference_type": "return", "reference_id": "ret-late", "created_at": closedAt.Add(30 * time.Minute)},
	)
	out, err := f.svc.GetSessionSummaryFromPayload(f.ctx, "sess-1")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	summary, _ := out.(map[string]any)["summary"].(map[string]any)
	byTender, _ := summary["refunds_by_tender"].(map[string]float64)
	if summary["total_refunds"] != 10.0 || summary["returns_count"] != 1 || byTender["cash"] != 10 {
		t.Fatalf("late return leaked into the session refunds: %v", summary)
	}
	if summary["cash_out"] != 10.0 {
		t.Fatalf("cash_out = %v, want 10 (the late refund's cash left out)", summary["cash_out"])
	}
	if moves, _ := summary["cash_movements"].([]types.CashMovement); len(moves) != 1 || moves[0].ReferenceID != "ret-1" {
		t.Fatalf("cash_movements = %v", moves)
	}
	late, _ := summary["late_returns"].([]map[string]any)
	if len(late) != 1 || late[0]["id"] != "ret-late" || late[0]["return_number"] != "RET-2" || late[0]["total"] != 7.0 {
		t.Fatalf("late_returns = %v", late)
	}
	totals, _ := summary["late_returns_summary"].(map[string]any)
	if lateTenders, _ := totals["by_tender"].(map[string]float64); totals["count"] != 1 || totals["total"] != 7.0 || lateTenders["cash"] != 7 {
		t.Fatalf("late_returns_summary = %v", totals)
	}
}

// Exchange credit a return held and another session paid out in cash later
// is that session's drawer cash: the return's own session still reports it
// as exchange credit. A payout on the same session, or with no session
// recorded, stays as the return shows it.
func TestRefundsPaidOnSession_ExchangeCreditPaidElsewhere(t *testing.T) {
	raw := map[string]any{
		"refunds": []any{
			map[string]any{"method": "card", "amount": 20.0},
			map[string]any{"method": "cash", "amount": 15.0},
			map[string]any{"method": "exchange_credit", "amount": 5.0},
		},
		"exchange_refunds": []any{
			map[string]any{"session_id": "sess-b", "amount": 12.0, "refunds": []any{map[string]any{"method": "cash", "amount": 12.0}}},
			map[string]any{"session_id": "sess-a", "amount": 3.0, "refunds": []any{map[string]any{"method": "cash", "amount": 3.0}}},
		},
	}
	ret := map[string]any{"id": "r1", "status": "completed", "total": 40.0, "raw_payload": raw}
	total, onA, err := sessionReturnRefunds("sess-a", []map[string]any{ret})
	if err != nil || total != 40 || onA["card"] != 20 || onA["cash"] != 3 || onA["exchange_credit"] != 17 {
		t.Fatalf("session a: total=%v tenders=%v err=%v", total, onA, err)
	}
	_, asStored, err := sessionReturnRefunds("", []map[string]any{ret})
	if err != nil || asStored["cash"] != 15 || asStored["exchange_credit"] != 5 {
		t.Fatalf("as stored: %v err=%v", asStored, err)
	}
}
