package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestNormalizeTenderKey(t *testing.T) {
	cases := map[string]string{
		"cash": "cash", "Cash_Payment": "cash", "cashless": "cashless", "cashapp": "cashapp",
		"card": "card", "credit_card": "card", "debit": "card", "visa": "card",
		"store_credit": "store_credit", "credit_note": "credit_note", "account_credit": "account_credit",
		"gift_card": "gift_card", "loyalty_points": "loyalty_points", "mobile_payment": "mobile", "": "unknown",
		"split": "unallocated",
	}
	for in, want := range cases {
		if got := normalizeTenderKey(in); got != want {
			t.Errorf("normalizeTenderKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSessionTenderTotals_PaymentRowsWin(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	for _, p := range []map[string]any{
		// Cash sale with change: 40 kept of a 50 note, plus a 2 cash tip.
		{"id": "p1", "reference_type": "sale", "reference_id": "s1", "payment_method": "cash", "amount": 42.0, "direction": "in", "status": "completed", "payment_type": "sale_payment"},
		// Split sale: store credit is not card, gift card is its own tender.
		{"id": "p2", "reference_type": "sale", "reference_id": "s2", "payment_method": "store_credit", "amount": 30.0, "direction": "in", "status": "completed", "payment_type": "sale_payment"},
		{"id": "p3", "reference_type": "sale", "reference_id": "s2", "payment_method": "card", "amount": 50.0, "direction": "in", "status": "completed", "payment_type": "sale_payment"},
		{"id": "p4", "reference_type": "sale", "reference_id": "s2", "payment_method": "gift_card", "amount": 20.0, "direction": "in", "status": "completed", "payment_type": "sale_payment"},
		// Reversal rows are not takings.
		{"id": "p5", "reference_type": "sale", "reference_id": "s2", "payment_method": "card", "amount": -50.0, "payment_type": "void_reversal", "status": "completed"},
		// Payments of a voided sale are ignored with the sale.
		{"id": "p6", "reference_type": "sale", "reference_id": "s3", "payment_method": "cash", "amount": 99.0, "direction": "in", "status": "completed", "payment_type": "sale_payment"},
	} {
		repo.Seed("Payment", p)
	}
	sales := []map[string]any{
		{"id": "s1", "status": "completed", "payment_method": "cash", "total": 40.0},
		{"id": "s2", "status": "completed", "payment_method": "split", "total": 100.0},
		{"id": "s3", "status": "voided", "payment_method": "cash", "total": 99.0},
		// Imported single-tender sales can have no payment rows.
		{"id": "s4", "status": "completed", "payment_method": "cash", "total": 10.0},
	}
	got, err := sessionTenderTotals(context.Background(), crud.NewCRUDPort(repo), sales)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{"cash": 52, "card": 50, "store_credit": 30, "gift_card": 20}
	if len(got) != len(want) {
		t.Fatalf("tenders = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("tender %s = %v, want %v (all: %v)", k, got[k], v, got)
		}
	}
}

func TestSessionTaxAndTenderBreakdownExcludesRefunds(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Payment", map[string]any{"id": "p1", "reference_type": "sale", "reference_id": "a", "payment_method": "cash", "amount": 100.0, "status": "completed", "direction": "in", "payment_type": "sale_payment"})
	repo.Seed("Payment", map[string]any{"id": "p2", "reference_type": "sale", "reference_id": "r", "payment_method": "card-refund", "amount": -20.0, "status": "completed"})
	sales := []map[string]any{
		{"id": "a", "status": "completed", "payment_method": "cash", "total": 100.0, "tax": 8.0},
		{"id": "r", "status": "completed", "payment_method": "card-refund", "total": -20.0, "tax": 0.0, "is_refund": true},
	}
	tax, tenders, err := sessionTaxAndTenderBreakdown(context.Background(), crud.NewCRUDPort(repo), sales)
	if err != nil {
		t.Fatal(err)
	}
	if tax != 8.0 {
		t.Fatalf("expected tax 8, got %v", tax)
	}
	if tenders["cash"] != 100.0 {
		t.Fatalf("expected cash tender 100, got %v", tenders["cash"])
	}
	if _, ok := tenders["card-refund"]; ok {
		t.Fatal("refund sale must not contribute to tender breakdown")
	}
}

func TestSumSessionTendersAndSalesLedger(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "status": "open",
	})
	repo.Seed("Sale", map[string]any{
		"id": "s1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1",
		"status": "completed", "total": 40.0, "tax": 4.0,
	})
	repo.Seed("Sale", map[string]any{
		"id": "s2", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1",
		"status": "voided", "total": 99.0, "tax": 9.0,
	})
	repo.Seed("Payment", map[string]any{
		"id": "p1", "reference_type": "sale", "reference_id": "s1",
		"payment_method": "cash", "amount": 40.0, "status": "completed", "payment_type": "sale_payment",
	})
	pos := testPOSRepo(repo)
	tenders, err := pos.SumSessionTenders(context.Background(), "t1", "c1", "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if tenders["cash"] != 40 {
		t.Fatalf("tenders = %v, want cash 40", tenders)
	}
	total, tax, count, err := pos.SumSessionSalesLedger(context.Background(), "t1", "c1", "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if total != 40 || tax != 4 || count != 1 {
		t.Fatalf("ledger total/tax/count = %v/%v/%v, want 40/4/1", total, tax, count)
	}
}
