package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestInvoiceIssuedEventByKind(t *testing.T) {
	cases := map[invoicekind.Kind]events.Type{
		invoicekind.Sales:          events.InvoiceCreated,
		invoicekind.Purchase:       events.BillIssued,
		invoicekind.SalesCredit:    events.CreditNoteIssued,
		invoicekind.PurchaseCredit: events.InvoiceCreated,
	}
	for kind, want := range cases {
		if got := invoiceIssuedEvent(kind); got != want {
			t.Errorf("invoiceIssuedEvent(%v) = %s, want %s", kind, got, want)
		}
	}
}

func TestOnlyPurchaseInvoicesAreSupplierBills(t *testing.T) {
	for typ, want := range map[string]bool{"purchase": true, "purchase_credit_note": false, "sales": false, "credit_note": false} {
		if got := isSupplierBill(map[string]any{"invoice_type": typ}); got != want {
			t.Errorf("isSupplierBill(%s) = %v, want %v", typ, got, want)
		}
	}
}

// A draft bill that waits for its approval chain is issued as its approvers
// were shown it: not to another supplier, at another rate or on other dates.
// A note may still change, and a draft nobody is deciding stays editable.
func TestPendingBillKeepsWhatIssuingFixes(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Invoice", map[string]any{
		"id": "bill-1", "tenant_id": "t1", "company_id": "c1", "invoice_type": invoicekind.TypePurchase,
		"status": "draft", "supplier_id": "sup-1", "supplier_name": "Acme", "currency": "USD", "exchange_rate": 1.0,
		"invoice_date": "2026-12-01", "due_at": "2026-12-31", "total": 50000.0,
	})
	mock.Seed("ApprovalWorkflow", map[string]any{
		"id": "aw-1", "tenant_id": "t1", "company_id": "c1",
		"entity_type": approvalchain.RecordSupplierBill, "entity_id": "bill-1", "status": "pending",
	})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
	for name, patch := range map[string]map[string]any{
		"supplier":        {"supplier_id": "sup-2"},
		"rate":            {"exchange_rate": 2.0},
		"invoice date":    {"invoice_date": "2026-11-01"},
		"due date":        {"due_at": "2027-03-31"},
		"kept a draft":    {"status": "draft", "supplier_id": "sup-2"},
		"goods receipt":   {"goods_receipt_id": "gr-9"},
		"echoed, changed": {"notes": "x", "supplier_id": "sup-2", "invoice_date": "2026-12-01"},
	} {
		if err := svc.invoiceNormalizeUpdate(ctx, "bill-1", patch); !apperr.IsConflict(err) {
			t.Errorf("%s changed while the bill waits for approval: got %v, want conflict", name, err)
		}
	}
	if err := svc.invoiceNormalizeUpdate(ctx, "bill-1", map[string]any{"notes": "check the delivery", "supplier_id": "sup-1", "invoice_date": "2026-12-01"}); err != nil {
		t.Errorf("a note on a pending bill, its fixed fields echoed: %v", err)
	}

	mock.Seed("ApprovalWorkflow", map[string]any{
		"id": "aw-1", "tenant_id": "t1", "company_id": "c1",
		"entity_type": approvalchain.RecordSupplierBill, "entity_id": "bill-1", "status": "rejected",
	})
	if err := svc.invoiceNormalizeUpdate(ctx, "bill-1", map[string]any{"supplier_id": "sup-2"}); err != nil {
		t.Errorf("a draft bill nobody is deciding: %v", err)
	}
}

func seedBillApprovalChain(mock *testutil.MockEntityRepository, minAmount float64) {
	mock.Seed(approvalchain.Entity, map[string]any{
		"id": "chain-bill-1", "tenant_id": "t1", "company_id": "c1",
		"name": "Bill sign-off", "record_type": approvalchain.RecordSupplierBill,
		"min_amount": minAmount, "is_active": true,
		"stages": []map[string]any{{
			"name": "Manager", "approver": map[string]any{"type": "role", "role": "manager"}, "required_approvals": 1,
		}},
	})
}

// seedEGPCompanyWithTodaysRate makes c1 an EGP company whose USD rate in
// force today is 50.
func seedEGPCompanyWithTodaysRate(mock *testutil.MockEntityRepository) {
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP"})
	mock.Seed("ExchangeRate", map[string]any{
		"id": "rate-today", "tenant_id": "t1", "company_id": "c1", "from_currency": "USD", "to_currency": "EGP",
		"rate": 50.0, "effective_date": time.Now().UTC().Format(time.DateOnly),
	})
}

// seedClosedJanuary closes (or locks) January 2026.
func seedClosedJanuary(mock *testutil.MockEntityRepository, status string) {
	mock.Seed("FiscalPeriod", map[string]any{"id": "jan", "tenant_id": "t1", "company_id": "c1", "name": "Jan",
		"start_date": "2026-01-01", "end_date": "2026-01-31", "status": status})
}

// chainRequestsOf lists the approval requests opened for a record.
func chainRequestsOf(t *testing.T, mock *testutil.MockEntityRepository, recordID string) []map[string]any {
	t.Helper()
	rows, _, err := mock.List(context.Background(), approvalchain.RequestEntity, map[string]any{"entity_id": recordID}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func requestPayload(t *testing.T, row map[string]any) map[string]any {
	t.Helper()
	payload, ok := row["raw_payload"].(map[string]any)
	if !ok {
		t.Fatalf("request raw_payload = %#v", row["raw_payload"])
	}
	return payload
}

func draftBill(id, currency string, total, rate float64) map[string]any {
	bill := map[string]any{
		"id": id, "tenant_id": "t1", "company_id": "c1", "invoice_type": invoicekind.TypePurchase, "status": "draft",
		"supplier_id": "sup-1", "supplier_name": "Acme", "supplier_invoice_ref": "INV-77", "currency": currency, "total": total,
	}
	if rate > 0 {
		bill["exchange_rate"] = rate
	}
	return bill
}

// A foreign-currency bill is matched on its total in the company's base
// currency, as a purchase order is: at its own exchange rate when it has one,
// else at today's. Its request carries that amount, which its notifications
// show in the company's currency.
func TestBillApprovalMatchesTheBaseCurrencyTotal(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedEGPCompanyWithTodaysRate(mock)
	seedBillApprovalChain(mock, 10000)
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})

	for _, c := range []struct {
		name   string
		bill   map[string]any
		routed bool
	}{
		{"USD 300 at today's 50 (15,000)", draftBill("bill-usd", "USD", 300, 0), true},
		{"USD 300 at its own 20 (6,000)", draftBill("bill-own-rate", "USD", 300, 20), false},
		{"EGP 300", draftBill("bill-egp", "EGP", 300, 0), false},
	} {
		routed, err := svc.routeBillApproval(ctx, c.bill["id"].(string), c.bill)
		if err != nil || routed != c.routed {
			t.Errorf("%s: routed = %v, %v; want %v", c.name, routed, err, c.routed)
		}
	}
	requests := chainRequestsOf(t, mock, "bill-usd")
	if len(requests) != 1 || requestPayload(t, requests[0])["amount"] != 15000.0 {
		t.Fatalf("request of the USD bill = %+v, want one for EGP 15,000", requests)
	}
}

// Bills issued together as the supplier's one invoice are matched on their
// combined total: two bills of 6,000 wait for a chain starting at 10,000, each
// on its own request for the 12,000 invoice. Alone, neither would.
func TestBatchedBillsWaitForTheChainCoveringTheirTotal(t *testing.T) {
	mock := newCompanyMock()
	seedBillApprovalChain(mock, 10000)
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})

	if routed, err := svc.routeBillApproval(ctx, "bill-a", draftBill("bill-a", "USD", 6000, 0)); routed || err != nil {
		t.Fatalf("a 6,000 bill alone: routed = %v, %v", routed, err)
	}
	batchCtx := approvalchain.WithBatch(ctx, approvalchain.Batch{
		RecordType: approvalchain.RecordSupplierBill, RecordIDs: []string{"bill-a", "bill-b"}, Amount: 12000,
	})
	for i, id := range []string{"bill-a", "bill-b"} {
		if routed, err := svc.routeBillApproval(batchCtx, id, draftBill(id, "USD", 6000, 0)); !routed || err != nil {
			t.Fatalf("%s of the batch: routed = %v, %v", id, routed, err)
		}
		requests := chainRequestsOf(t, mock, id)
		if len(requests) != 1 {
			t.Fatalf("%s: %d requests, want 1", id, len(requests))
		}
		payload := requestPayload(t, requests[0])
		if want := fmt.Sprintf("Acme INV-77 (bill %d of 2)", i+1); payload["amount"] != 12000.0 || payload["reference"] != want {
			t.Fatalf("%s request = %+v, want 12,000 labelled %q", id, payload, want)
		}
	}
	// A bill the batch does not name is matched on its own total.
	if routed, err := svc.routeBillApproval(batchCtx, "bill-c", draftBill("bill-c", "USD", 6000, 0)); routed || err != nil {
		t.Fatalf("a bill outside the batch: routed = %v, %v", routed, err)
	}
}

// A bill dated in a closed period is refused when it is issued, with the
// message it gets without a chain: held, its approval could never post it. A
// finance administrator may still send one dated in a soft-closed period (the
// override is recorded when it posts); a locked period refuses everyone.
func TestBillInAClosedPeriodIsRefusedNotHeld(t *testing.T) {
	january := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	bill := func() map[string]any {
		b := draftBill("bill-jan", "USD", 500, 0)
		b["invoice_date"] = "2026-01-15"
		return b
	}
	for _, c := range []struct {
		status string
		admin  bool
		held   bool
	}{
		{"closed", false, false},
		{"closed", true, true},
		{"locked", true, false},
	} {
		mock := newCompanyMock()
		seedClosedJanuary(mock, c.status)
		seedBillApprovalChain(mock, 0)
		svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
		if c.admin {
			svc.authz = allowAllAuthz{}
		}
		routed, err := svc.routeBillApproval(ctx, "bill-jan", bill())
		if c.held {
			if err != nil || !routed {
				t.Fatalf("%s period, admin: routed = %v, %v; want held", c.status, routed, err)
			}
			if rows, _, _ := mock.List(ctx, "AuditLog", nil, 10, 0); len(rows) != 0 {
				t.Fatalf("holding the bill recorded a posting override: %+v", rows)
			}
			continue
		}
		withoutChain := svc.validatePostingPeriodOpen(ctx, "t1", "c1", january)
		if withoutChain == nil || err == nil || err.Error() != withoutChain.Error() || routed {
			t.Fatalf("%s period (admin %v): routed = %v, err = %v; want refused with %v", c.status, c.admin, routed, err, withoutChain)
		}
		if requests := chainRequestsOf(t, mock, "bill-jan"); len(requests) != 0 {
			t.Fatalf("%s period: a request was opened: %+v", c.status, requests)
		}
	}
}
