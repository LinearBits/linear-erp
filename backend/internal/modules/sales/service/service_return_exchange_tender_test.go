package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A sale paid with an exchange_credit tender moved no money for that part:
// returning it through original_payment must not hand the credit back as a
// "completed" refund (nothing paid, and the credit spendable again). Only the
// money tenders are given back; the rest needs cash or store credit.
func TestProcessReturn_OriginalPaymentSkipsExchangeCreditTender(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(
		map[string]any{"payment_method": exchangeCreditTender, "amount": 80.0},
		map[string]any{"payment_method": "cash", "amount": 30.0},
	)
	ctx := testutil.ScopedContext(t, "t1", "c1", "u1", "admin")

	h.returns.resp = oneLineValidation(35, 0)
	_, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "over", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err == nil || !strings.Contains(err.Error(), "choose cash or store credit") {
		t.Fatalf("a refund larger than the money tenders: err = %v", err)
	}

	h.returns.resp = oneLineValidation(30, 0)
	out, err := h.svc.ProcessReturn(ctx, ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "within", RegisterID: "reg-1", SessionID: "sess-1",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Refunds) != 1 || out.Refunds[0].Method != "cash" || out.Refunds[0].Amount != 30 {
		t.Fatalf("refunds = %+v, want 30 cash only", out.Refunds)
	}
}

// return_date is the return's instant (the database refuses a return dated
// before its sale, and a day stamp at UTC midnight is before any sale of that
// day): it must equal returned_at, never a truncated day.
func TestProcessReturn_ReturnDateIsTheReturnInstant(t *testing.T) {
	h := newReturnHarness(t, permissiveAuthPort{})
	h.seedSale(map[string]any{"payment_method": "cash", "amount": 110.0})
	h.returns.resp = oneLineValidation(35, 0)
	if _, err := h.svc.ProcessReturn(testutil.ScopedContext(t, "t1", "c1", "u1", "admin"), ProcessReturnRequest{
		SaleID: "s1", IdempotencyKey: "instant", RegisterID: "reg-1", SessionID: "sess-1", RefundMethod: "cash",
		Items: []ProcessReturnItem{{ProductID: "p1", Quantity: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	rows := listRows(t, h, "Return", map[string]any{"sale_id": "s1"})
	if len(rows) != 1 {
		t.Fatalf("returns = %d", len(rows))
	}
	date, at := conv.ToTime(rows[0]["return_date"]), conv.ToTime(rows[0]["returned_at"])
	if date.IsZero() || !date.Equal(at) {
		t.Fatalf("return_date %v, returned_at %v", date, at)
	}
}
