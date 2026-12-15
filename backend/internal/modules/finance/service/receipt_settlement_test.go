package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// receiptFixture is an EGP company with two open invoices of one customer,
// the older due first.
func receiptFixture(t *testing.T) (*testutil.MockEntityRepository, *stubFinanceRepo) {
	t.Helper()
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1"})
	for _, inv := range []map[string]any{
		{"id": "inv-old", "invoice_number": "INV-1", "due_at": "2026-09-01T00:00:00Z"},
		{"id": "inv-new", "invoice_number": "INV-2", "due_at": "2026-10-01T00:00:00Z"},
	} {
		for k, v := range map[string]any{
			"tenant_id": "t1", "company_id": "c1", "invoice_type": "sales", "status": "sent", "customer_id": "cust-1",
			"currency": "EGP", "total": 114.0, "balance_due": 114.0, "amount_paid": 0.0,
		} {
			inv[k] = v
		}
		mock.Seed("Invoice", inv)
	}
	finance := &stubFinanceRepo{
		accountsByType: map[string]string{"cash": "cash", "accounts_receivable": "ar"},
		journalsByKey:  journaledInvoices("inv-old", "inv-new"),
	}
	return mock, finance
}

func invoiceSettlement(t *testing.T, mock *testutil.MockEntityRepository, ctx context.Context, id string) (any, any, any) {
	t.Helper()
	inv, err := mock.Get(ctx, "Invoice", id)
	if err != nil {
		t.Fatal(err)
	}
	return inv["status"], inv["amount_paid"], inv["balance_due"]
}

// A receipt on account settles the customer's open invoices oldest due
// first; the invoices show paid, not just the customer's balance.
func TestProcessPaymentAccounting_ReceiptOnAccountSettlesOldestFirst(t *testing.T) {
	mock, finance := receiptFixture(t)
	mock.Seed("Payment", map[string]any{"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-1",
		"payment_type": "receipt", "status": "completed", "amount": 150.0, "currency": "EGP", "payment_method": "cash",
		"direction": "in", "customer_id": "cust-1", "paid_at": "2026-10-05T10:00:00Z"})
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-1"}); err != nil {
		t.Fatal(err)
	}
	if st, paid, due := invoiceSettlement(t, mock, ctx, "inv-old"); st != "paid" || paid != 114.0 || due != 0.0 {
		t.Fatalf("older invoice = %v paid %v due %v, want paid in full", st, paid, due)
	}
	if st, paid, due := invoiceSettlement(t, mock, ctx, "inv-new"); st != "partially_paid" || paid != 36.0 || due != 78.0 {
		t.Fatalf("newer invoice = %v paid %v due %v, want 36 applied", st, paid, due)
	}
	assertLedger(t, finance.createdEntries, map[string]float64{"cash": 150, "ar": -150})
}

// A receipt naming an invoice pays it first, up to its balance; the rest
// goes to the customer's other open invoices oldest first.
func TestProcessPaymentAccounting_NamedInvoiceFirstThenOldest(t *testing.T) {
	mock, finance := receiptFixture(t)
	mock.Seed("Payment", map[string]any{"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-1",
		"payment_type": "receipt", "status": "completed", "amount": 150.0, "currency": "EGP", "payment_method": "cash",
		"direction": "in", "customer_id": "cust-1", "reference_type": "invoice", "reference_id": "inv-new",
		"paid_at": "2026-10-05T10:00:00Z"})
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-1"}); err != nil {
		t.Fatal(err)
	}
	if st, _, due := invoiceSettlement(t, mock, ctx, "inv-new"); st != "paid" || due != 0.0 {
		t.Fatalf("named invoice = %v due %v, want paid", st, due)
	}
	if st, paid, _ := invoiceSettlement(t, mock, ctx, "inv-old"); st != "partially_paid" || paid != 36.0 {
		t.Fatalf("older invoice = %v paid %v, want the 36 left over", st, paid)
	}
	assertLedger(t, finance.createdEntries, map[string]float64{"cash": 150, "ar": -150})
}

// An issued credit note settles the invoice its reference names first.
func TestApplyCustomerCredits_CreditNoteGoesToItsInvoiceFirst(t *testing.T) {
	mock, finance := receiptFixture(t)
	mock.Seed("Invoice", map[string]any{"id": "cn-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "CN-1",
		"invoice_type": "credit_note", "status": "sent", "customer_id": "cust-1", "currency": "EGP", "reference": "INV-2",
		"total": 22.8, "balance_due": 22.8, "amount_paid": 0.0})
	finance.journalsByKey = journaledInvoices("inv-old", "inv-new", "cn-1")
	svc, ctx := newHookTestService(t, mock, finance)
	if err := svc.applyCustomerCredits(ctx, "t1", "c1", "cust-1"); err != nil {
		t.Fatal(err)
	}
	if _, paid, due := invoiceSettlement(t, mock, ctx, "inv-new"); paid != 22.8 || due != 91.2 {
		t.Fatalf("referenced invoice paid %v due %v, want the credit note applied", paid, due)
	}
	if _, paid, _ := invoiceSettlement(t, mock, ctx, "inv-old"); paid != 0.0 {
		t.Fatalf("older invoice paid %v, want untouched", paid)
	}
	if st, _, due := invoiceSettlement(t, mock, ctx, "cn-1"); st != "paid" || due != 0.0 {
		t.Fatalf("credit note = %v due %v, want fully applied", st, due)
	}
}
