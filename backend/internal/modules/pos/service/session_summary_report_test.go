package service

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// A return refunded on an open session adds to its total_refunds; a closed
// session takes no more returns.
func TestAddSessionRefund(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 0.0})
	if err := f.svc.AddSessionRefund(f.ctx, "t1", "c1", "sess-1", 15); err != nil {
		t.Fatalf("refund on open session: %v", err)
	}
	row, err := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if err != nil || row["total_refunds"] != 15.0 {
		t.Fatalf("total_refunds = %v (%v), want 15", row["total_refunds"], err)
	}
	if _, err := f.repo.Update(f.ctx, "CashierSession", "sess-1", map[string]any{"status": "closed"}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.AddSessionRefund(f.ctx, "t1", "c1", "sess-1", 5); err == nil {
		t.Fatal("a closed session took a refund")
	}
}

// The session summary the X/Z report prints: voids are left out, returns
// refunded on the session are in, and every drawer movement type counts.
func TestSessionSummary_ReportFigures(t *testing.T) {
	now := time.Now()
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0},
		map[string]any{"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "completed", "total": 60.0, "tax": 6.0, "created_at": now},
		map[string]any{"id": "sale-2", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "partially_refunded", "total": 40.0, "tax": 4.0, "created_at": now},
		map[string]any{"id": "sale-void", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "voided", "total": 99.0, "tax": 9.0, "created_at": now})
	for _, p := range []map[string]any{
		{"id": "p1", "reference_id": "sale-1", "payment_method": "cash", "amount": 60.0},
		{"id": "p2", "reference_id": "sale-2", "payment_method": "card", "amount": 40.0},
		{"id": "p3", "reference_id": "sale-void", "payment_method": "cash", "amount": 99.0},
	} {
		p["tenant_id"], p["company_id"], p["reference_type"], p["status"], p["direction"] = "t1", "c1", "sale", "completed", "in"
		f.repo.Seed("Payment", p)
	}
	f.repo.Seed("Return", map[string]any{
		"id": "ret-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "sale_id": "sale-2", "status": "completed", "total": 15.0,
		"raw_payload": map[string]any{"refunds": []any{
			map[string]any{"method": "cash", "amount": 10.0},
			map[string]any{"method": "card", "amount": 5.0},
		}},
	})
	for _, m := range []map[string]any{
		{"id": "m1", "movement_type": "drop", "amount": 50.0},
		{"id": "m2", "movement_type": "refund", "amount": 10.0, "reference_type": "return"},
		{"id": "m3", "movement_type": "expense", "amount": 3.0},
		{"id": "m4", "movement_type": "tip_payout", "amount": 2.0},
		{"id": "m5", "movement_type": "pay_in", "amount": 7.0},
		{"id": "m6", "movement_type": "cash_in", "amount": 20.0},
	} {
		m["tenant_id"], m["company_id"], m["session_id"], m["register_id"] = "t1", "c1", "sess-1", "reg-1"
		f.repo.Seed("CashMovement", m)
	}

	out, err := f.svc.GetSessionSummaryFromPayload(f.ctx, "sess-1")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	summary, _ := out.(map[string]any)["summary"].(map[string]any)
	checks := map[string]any{
		"total_sales":        100.0,
		"total_tax":          10.0,
		"total_transactions": 2,
		"total_refunds":      15.0,
		"net_sales":          85.0,
		"returns_count":      1,
		"total_cash":         60.0,
		"total_card":         40.0,
		"cash_in":            27.0,
		"cash_out":           65.0,
		// 100 opening + 60 cash sales + 27 in - 65 out.
		"expected_cash":        122.0,
		"expected_cash_source": "current_ledger",
	}
	for k, want := range checks {
		if summary[k] != want {
			t.Errorf("%s = %v, want %v", k, summary[k], want)
		}
	}
	refunds, _ := summary["refunds_by_tender"].(map[string]float64)
	if refunds["cash"] != 10 || refunds["card"] != 5 {
		t.Errorf("refunds_by_tender = %v", summary["refunds_by_tender"])
	}
	byType, _ := summary["cash_movements_by_type"].(map[string]float64)
	if byType["drop"] != 50 || byType["refund"] != 10 || byType["expense"] != 3 || byType["tip_payout"] != 2 || byType["pay_in"] != 7 || byType["cash_in"] != 20 {
		t.Errorf("cash_movements_by_type = %v", summary["cash_movements_by_type"])
	}
}

// leanReturnListCRUD lists returns as the entity repository does: without
// raw_payload unless the caller names the fields it reads (__fields).
type leanReturnListCRUD struct{ plugincaps.CRUDPort }

func (p leanReturnListCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	fields, _ := filters["__fields"].([]string)
	rows, total, err := p.CRUDPort.List(ctx, entity, filters, limit, offset)
	if err != nil || entity != "Return" {
		return rows, total, err
	}
	for i, row := range rows {
		projected := make(map[string]any, len(row))
		for key, value := range row {
			if slices.Contains(fields, key) || (len(fields) == 0 && key != "raw_payload") {
				projected[key] = value
			}
		}
		rows[i] = projected
	}
	return rows, total, nil
}

// The summary names the tenders its returns refunded through although a
// Return list carries no raw_payload by default.
func TestSessionSummary_RefundTendersFromALeanReturnList(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 0.0})
	f.repo.Seed("Return", map[string]any{
		"id": "ret-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "sale_id": "sale-2", "status": "completed", "total": 15.0,
		"raw_payload": map[string]any{"refunds": []any{
			map[string]any{"method": "cash", "amount": 10.0},
			map[string]any{"method": "card", "amount": 5.0},
		}},
	})
	svc := NewService(POSTestDeps(leanReturnListCRUD{crud.NewCRUDPort(f.repo)}), testPOSRepo(f.repo)).(*DefaultService)
	out, err := svc.GetSessionSummaryFromPayload(f.ctx, "sess-1")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	summary, _ := out.(map[string]any)["summary"].(map[string]any)
	refunds, _ := summary["refunds_by_tender"].(map[string]float64)
	if summary["total_refunds"] != 15.0 || refunds["cash"] != 10 || refunds["card"] != 5 || refunds["unknown"] != 0 {
		t.Fatalf("total_refunds = %v, refunds_by_tender = %v", summary["total_refunds"], summary["refunds_by_tender"])
	}
}

func TestSessionSummary_ExcludesCancelledReturns(t *testing.T) {
	now := time.Now()
	f := newCloseFixture(t, map[string]any{"opening_balance": 0.0},
		map[string]any{"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "completed", "total": 40.0, "tax": 0.0, "created_at": now})
	f.repo.Seed("Payment", map[string]any{
		"id": "p1", "tenant_id": "t1", "company_id": "c1", "reference_id": "sale-1", "reference_type": "sale",
		"payment_method": "cash", "amount": 40.0, "status": "completed", "direction": "in",
	})
	f.repo.Seed("Return", map[string]any{
		"id": "ret-ok", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "completed", "total": 5.0,
		"raw_payload": map[string]any{"refunds": []any{map[string]any{"method": "cash", "amount": 5.0}}},
	})
	f.repo.Seed("Return", map[string]any{
		"id": "ret-cancel", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1", "status": "cancelled", "total": 8.0,
		"raw_payload": map[string]any{"refunds": []any{map[string]any{"method": "cash", "amount": 8.0}}},
	})
	out, err := f.svc.GetSessionSummaryFromPayload(f.ctx, "sess-1")
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	summary, _ := out.(map[string]any)["summary"].(map[string]any)
	if summary["returns_count"] != 1 || summary["total_refunds"] != 5.0 {
		t.Fatalf("returns_count/total_refunds = %v/%v, want 1/5", summary["returns_count"], summary["total_refunds"])
	}
}
