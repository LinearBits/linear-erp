package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A supplier payment that waits for its approval chain keeps what its
// approvers were shown: the chain was matched on the amount, and approval
// completes the row as it is then. Notes may still change.
func TestPendingSupplierPaymentCannotChangeWhileItWaitsForApproval(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	old := map[string]any{
		"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "supplier_id": "sup-1",
		"payment_type": "disbursement", "direction": "out", "status": "pending", "currency": "USD", "amount": 1000.0,
	}
	mock.Seed("Payment", old)
	mock.Seed("ApprovalWorkflow", map[string]any{
		"id": "aw-1", "tenant_id": "t1", "company_id": "c1",
		"entity_type": approvalchain.RecordSupplierPayment, "entity_id": "pay-1", "status": "pending",
	})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	with := func(patch map[string]any) map[string]any {
		merged := map[string]any{}
		for k, v := range old {
			merged[k] = v
		}
		for k, v := range patch {
			merged[k] = v
		}
		return merged
	}
	for name, patch := range map[string]map[string]any{
		"amount":   {"amount": 100000.0},
		"supplier": {"supplier_id": "sup-2"},
		"bill":     {"reference_type": "invoice", "reference_id": "bill-9"},
		"complete": {"status": "completed"},
	} {
		if err := svc.refuseCompletingPendingPayment(ctx, "pay-1", old, with(patch)); !apperr.IsConflict(err) {
			t.Errorf("%s changed while pending approval: got %v, want conflict", name, err)
		}
	}
	if err := svc.refuseCompletingPendingPayment(ctx, "pay-1", old, with(map[string]any{"notes": "call the supplier first"})); err != nil {
		t.Errorf("a note on a pending payment: %v", err)
	}
}

func supplierPaymentDoc(currency string, amount, rate float64) map[string]any {
	doc := map[string]any{
		"tenant_id": "t1", "company_id": "c1", "supplier_id": "sup-1", "payment_type": "disbursement",
		"direction": "out", "status": "completed", "currency": currency, "amount": amount,
	}
	if rate > 0 {
		doc["exchange_rate"] = rate
	}
	return doc
}

// A foreign-currency supplier payment is matched on its amount in the
// company's base currency (at its own rate, else today's), both when it is
// held and when its request is opened, which carries that amount.
func TestSupplierPaymentApprovalMatchesTheBaseCurrencyAmount(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedEGPCompanyWithTodaysRate(mock)
	seedSupplierPaymentApprovalChain(mock, 10000)
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})

	for _, c := range []struct {
		name string
		doc  map[string]any
		held bool
	}{
		{"USD 300 at today's 50 (15,000)", supplierPaymentDoc("USD", 300, 0), true},
		{"USD 300 at its own 20 (6,000)", supplierPaymentDoc("USD", 300, 20), false},
		{"EGP 300", supplierPaymentDoc("EGP", 300, 0), false},
	} {
		if err := svc.holdSupplierPaymentForApproval(ctx, c.doc); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if held := c.doc["status"] == "pending"; held != c.held {
			t.Errorf("%s: held = %v, want %v", c.name, held, c.held)
		}
	}

	held := supplierPaymentDoc("USD", 300, 0)
	held["id"], held["status"], held["payment_number"], held["supplier_name"] = "pay-usd", "pending", "PAY-1", "Acme"
	mock.Seed("Payment", held)
	if err := svc.routeSupplierPayment(ctx, "pay-usd"); err != nil {
		t.Fatal(err)
	}
	requests := chainRequestsOf(t, mock, "pay-usd")
	if len(requests) != 1 || requestPayload(t, requests[0])["amount"] != 15000.0 {
		t.Fatalf("request of the held payment = %+v, want one for EGP 15,000", requests)
	}
}

// A company with no supplier payment chain is never asked for today's rate:
// a foreign payment without one is completed as before, and the same payment
// is refused only once a chain could cover it.
func TestSupplierPaymentWithoutAChainNeedsNoRate(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP"})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})

	doc := supplierPaymentDoc("USD", 300, 0)
	if err := svc.holdSupplierPaymentForApproval(ctx, doc); err != nil || doc["status"] != "completed" {
		t.Fatalf("no chain: err = %v, status %v; want completed with no rate asked for", err, doc["status"])
	}
	seedSupplierPaymentApprovalChain(mock, 10000)
	if err := svc.holdSupplierPaymentForApproval(ctx, supplierPaymentDoc("USD", 300, 0)); err == nil {
		t.Fatal("with a chain, a foreign payment with no rate must ask for one")
	}
}

// A supplier payment dated in a closed period is refused when it is saved,
// with the message it gets without a chain, instead of being held for an
// approval that could never post it. An undated one is paid today.
func TestSupplierPaymentInAClosedPeriodIsRefusedNotHeld(t *testing.T) {
	mock := newCompanyMock()
	seedClosedJanuary(mock, "closed")
	seedSupplierPaymentApprovalChain(mock, 0)
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})

	doc := supplierPaymentDoc("USD", 500, 0)
	doc["paid_at"] = "2026-01-15"
	withoutChain := svc.validatePostingPeriodOpen(ctx, "t1", "c1", time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC))
	err := svc.holdSupplierPaymentForApproval(ctx, doc)
	if withoutChain == nil || err == nil || err.Error() != withoutChain.Error() || doc["status"] != "completed" {
		t.Fatalf("payment dated in a closed period: err = %v, status %v; want refused with %v", err, doc["status"], withoutChain)
	}

	undated := supplierPaymentDoc("USD", 500, 0)
	if err := svc.holdSupplierPaymentForApproval(ctx, undated); err != nil || undated["status"] != "pending" {
		t.Fatalf("undated payment: err = %v, status %v; want held", err, undated["status"])
	}
}
