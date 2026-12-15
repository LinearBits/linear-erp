package service

import (
	"context"
	"testing"
)

type sessionTenderTestRows struct{ payments []map[string]any }

func (r sessionTenderTestRows) List(_ context.Context, _ string, _ map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	return r.payments, int64(len(r.payments)), nil
}

func TestSessionTenderTotalsLegacySingleTenderFallback(t *testing.T) {
	sales := []map[string]any{
		{"id": "legacy-cash", "status": "completed", "payment_method": "cash", "total": 10.0},
		{"id": "legacy-card", "status": "completed", "payment_method": "card", "total": 5.0},
		{"id": "ambiguous-split", "status": "completed", "payment_method": "split", "total": 9.0},
		{"id": "payment-backed", "status": "completed", "payment_method": "cash", "total": 10.0},
		{"id": "pending-payment", "status": "completed", "payment_method": "cash", "total": 7.0},
		{"id": "deleted-payment", "status": "completed", "payment_method": "cash", "total": 4.0},
	}
	rows := sessionTenderTestRows{payments: []map[string]any{
		{"id": "paid", "reference_id": "payment-backed", "payment_type": "sale_payment", "status": "completed", "direction": "in", "payment_method": "cash", "amount": 8.0},
		{"id": "pending", "reference_id": "pending-payment", "payment_type": "sale_payment", "status": "pending", "direction": "in", "payment_method": "cash", "amount": 7.0},
		{"id": "deleted", "reference_id": "deleted-payment", "payment_type": "sale_payment", "status": "completed", "direction": "in", "payment_method": "cash", "amount": 4.0, "deleted_at": "2026-01-01T00:00:00Z"},
	}}
	got, err := sessionTenderTotals(context.Background(), rows, sales)
	if err != nil || got[tenderCash] != 22 || got[tenderCard] != 5 || got[tenderUnallocated] != 9 || len(got) != 3 {
		t.Fatalf("legacy tender totals = %v, err = %v", got, err)
	}
}

func TestPaymentIsSaleTaking_RequiresCompletedSaleInflow(t *testing.T) {
	base := map[string]any{"payment_type": "sale_payment", "status": "completed", "direction": "in"}
	if !paymentIsSaleTaking(base) {
		t.Fatal("completed sale inflow was excluded")
	}
	for field, value := range map[string]any{
		"payment_type": "customer_settlement",
		"status":       "pending",
		"direction":    "out",
	} {
		payment := map[string]any{"payment_type": base["payment_type"], "status": base["status"], "direction": base["direction"]}
		payment[field] = value
		if paymentIsSaleTaking(payment) {
			t.Errorf("accepted %s=%v as a sale taking", field, value)
		}
		delete(payment, field)
		if paymentIsSaleTaking(payment) {
			t.Errorf("accepted missing %s as a sale taking", field)
		}
	}
}

func TestSaleTenderAmountsRejectsInvalidPaymentAmount(t *testing.T) {
	for _, amount := range []any{nil, "invalid", -1.0} {
		if _, err := saleTenderAmounts([]map[string]any{{"id": "payment-1", "payment_method": "cash", "amount": amount, "payment_type": "sale_payment", "status": "completed", "direction": "in"}}); err == nil {
			t.Errorf("accepted sale payment amount %v", amount)
		}
	}
	got, err := saleTenderAmounts([]map[string]any{{"id": "payment-1", "payment_method": "cash", "amount": "12.50", "payment_type": "sale_payment", "status": "completed", "direction": "in"}})
	if err != nil || got[tenderCash] != 12.5 {
		t.Fatalf("valid payment totals = %v, err = %v", got, err)
	}
}

func TestReturnRefundAllocation_PropagatesParseError(t *testing.T) {
	if _, err := returnRefundAllocation("{not-json"); err == nil {
		t.Fatal("invalid JSON was swallowed")
	}
	got, err := returnRefundAllocation(map[string]any{
		"refunds": []any{map[string]any{"method": "cash", "amount": 4.5}},
	})
	if err != nil || len(got.Refunds) != 1 || got.Refunds[0].Method != "cash" || got.Refunds[0].Amount != 4.5 {
		t.Fatalf("got %+v err=%v", got, err)
	}
}

func TestSessionReturnRefunds_PropagatesParseError(t *testing.T) {
	_, _, err := sessionReturnRefunds("", []map[string]any{
		{"status": "completed", "total": 10.0, "raw_payload": "{not-json"},
	})
	if err == nil {
		t.Fatal("invalid return payload was swallowed")
	}
}

func TestSessionReturnRefunds_OnlyCompleted(t *testing.T) {
	returns := []map[string]any{
		{"status": "completed", "total": 5.0, "raw_payload": map[string]any{"refunds": []any{map[string]any{"method": "cash", "amount": 5.0}}}},
		{"status": "pending", "total": 10.0, "raw_payload": map[string]any{"refunds": []any{map[string]any{"method": "cash", "amount": 10.0}}}},
		{"status": "failed", "total": 20.0, "raw_payload": map[string]any{"refunds": []any{map[string]any{"method": "cash", "amount": 20.0}}}},
		{"total": 30.0, "raw_payload": map[string]any{"refunds": []any{map[string]any{"method": "cash", "amount": 30.0}}}},
	}
	completed := completedSessionReturns(returns)
	if len(completed) != 1 {
		t.Fatalf("completed returns = %d, want 1", len(completed))
	}
	total, byTender, err := sessionReturnRefunds("", returns)
	if err != nil || total != 5 || byTender["cash"] != 5 {
		t.Fatalf("refunds = %v / %v, err = %v", total, byTender, err)
	}
}

func TestSessionReturnRefunds_ReportsUnallocatedRefunds(t *testing.T) {
	total, byTender, err := sessionReturnRefunds("", []map[string]any{
		{"id": "missing", "status": "completed", "total": 10.0},
		{"id": "short", "status": "completed", "total": 10.0, "raw_payload": map[string]any{"refunds": []any{map[string]any{"method": "cash", "amount": 5.0}}}},
	})
	if err != nil || total != 20 || byTender["cash"] != 5 || byTender["unknown"] != 15 {
		t.Fatalf("refunds = %v / %v, err = %v", total, byTender, err)
	}
}

func TestSessionReturnRefunds_RejectsInvalidAllocation(t *testing.T) {
	for _, ret := range []map[string]any{
		{"id": "bad-total", "status": "completed", "total": "unknown", "raw_payload": map[string]any{"refunds": []any{map[string]any{"method": "cash", "amount": 5.0}}}},
		{"id": "bad-method", "status": "completed", "total": 5.0, "raw_payload": map[string]any{"refunds": []any{map[string]any{"amount": 5.0}}}},
		{"id": "overallocated", "status": "completed", "total": 5.0, "raw_payload": map[string]any{"refunds": []any{map[string]any{"method": "cash", "amount": 10.0}}}},
	} {
		if _, _, err := sessionReturnRefunds("", []map[string]any{ret}); err == nil {
			t.Errorf("accepted invalid refund allocation for %v", ret["id"])
		}
	}
}
