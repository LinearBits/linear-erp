package service

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestInvoiceSettlementTracksPaidDate(t *testing.T) {
	mock := newCompanyMock()
	mock.Seed("Invoice", map[string]any{
		"id": "invoice-paid-date", "tenant_id": "t1", "company_id": "c1",
		"invoice_type": "sales", "status": "sent", "currency": "USD", "total": 10.0,
		"amount_paid": 0.0, "balance_due": 10.0,
	})
	svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{journalsByKey: journaledInvoices("invoice-paid-date")})
	paidOn := time.Date(2026, time.October, 5, 10, 30, 0, 0, time.UTC)
	invoice, err := mock.Get(ctx, "Invoice", "invoice-paid-date")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.setInvoiceSettlement(ctx, invoice, 10, 0, paidOn); err != nil {
		t.Fatal(err)
	}
	invoice, err = mock.Get(ctx, "Invoice", "invoice-paid-date")
	if err != nil {
		t.Fatal(err)
	}
	if got := conv.ToTime(invoice["paid_at"]); !got.Equal(paidOn) {
		t.Fatalf("paid_at = %v, want %v", got, paidOn)
	}
	if err := svc.setInvoiceSettlement(ctx, invoice, 5, 5, time.Time{}); err != nil {
		t.Fatal(err)
	}
	invoice, err = mock.Get(ctx, "Invoice", "invoice-paid-date")
	if err != nil {
		t.Fatal(err)
	}
	if got := conv.ToTime(invoice["paid_at"]); !got.IsZero() {
		t.Fatalf("reopened invoice retained paid_at %v", got)
	}
}

func TestAllocDecimals_JPYAndKWD(t *testing.T) {
	if got := allocDecimals(map[string]any{"currency": "JPY"}); got != 0 {
		t.Fatalf("JPY decimals = %d, want 0", got)
	}
	if got := allocDecimals(map[string]any{"currency": "KWD"}); got != 3 {
		t.Fatalf("KWD decimals = %d, want 3", got)
	}
	if got := allocDecimals(map[string]any{}); got != money.MaxDecimals {
		t.Fatalf("blank currency decimals = %d, want %d", got, money.MaxDecimals)
	}
}

func TestRoundAlloc_JPYAndKWD(t *testing.T) {
	jpy := map[string]any{"currency": "JPY"}
	if got := roundAlloc(100.6, jpy); got != 101 {
		t.Fatalf("JPY 100.6 = %v, want 101", got)
	}
	if got := roundAlloc(100.4, jpy); got != 100 {
		t.Fatalf("JPY 100.4 = %v, want 100", got)
	}
	kwd := map[string]any{"currency": "KWD"}
	if got := roundAlloc(1.2344, kwd); got != 1.234 {
		t.Fatalf("KWD 1.2344 = %v, want 1.234", got)
	}
	if got := roundAlloc(1.2346, kwd); got != 1.235 {
		t.Fatalf("KWD 1.2346 = %v, want 1.235", got)
	}
}

func TestExceedsAlloc_UsesMinorUnits(t *testing.T) {
	jpy := map[string]any{"currency": "JPY"}
	if exceedsAlloc(100.4, 100, jpy) {
		t.Fatal("JPY 100.4 vs 100 should not exceed after 0-decimal rounding")
	}
	if !exceedsAlloc(100.6, 100, jpy) {
		t.Fatal("JPY 100.6 vs 100 should exceed")
	}
	kwd := map[string]any{"currency": "KWD"}
	if exceedsAlloc(1.2344, 1.234, kwd) {
		t.Fatal("KWD 1.2344 vs 1.234 should not exceed after 3-decimal rounding")
	}
	if !exceedsAlloc(1.2346, 1.234, kwd) {
		t.Fatal("KWD 1.2346 vs 1.234 should exceed")
	}
}

func TestAllocationRequestsRejectInvalidAmounts(t *testing.T) {
	for _, amount := range []float64{-1, math.NaN(), math.Inf(1)} {
		svc, ctx := newInvoicePricingService(t)
		if _, err := svc.AllocatePayment(ctx, types.AllocatePaymentRequest{
			PaymentID: "payment-1", InvoiceID: "invoice-1", Amount: amount,
		}); !apperr.IsBadRequest(err) {
			t.Fatalf("payment amount %v: got %v, want validation error", amount, err)
		}
		if _, err := svc.ApplyCreditNote(ctx, types.ApplyCreditNoteRequest{
			CreditNoteID: "note-1", InvoiceID: "invoice-1", Amount: amount,
		}); !apperr.IsBadRequest(err) {
			t.Fatalf("credit amount %v: got %v, want validation error", amount, err)
		}
	}
}

func TestAllocationRejectsMalformedStoredPaymentAmount(t *testing.T) {
	for _, tc := range []struct {
		name   string
		amount any
	}{
		{"missing", nil}, {"nonnumeric", "bad"}, {"zero", 0.0},
		{"negative", -1.0}, {"nonfinite", "Inf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := newCompanyMock()
			mock.Seed("Invoice", map[string]any{
				"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
				"invoice_type": "sales", "status": "sent", "currency": "USD", "total": 10.0,
				"amount_paid": 0.0, "balance_due": 10.0,
			})
			mock.Seed("Payment", map[string]any{
				"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
				"payment_type": "receipt", "status": "completed", "currency": "USD", "amount": tc.amount,
			})
			finance := &stubFinanceRepo{}
			svc, ctx := newHookTestService(t, mock, finance)
			if _, err := svc.AllocatePayment(ctx, types.AllocatePaymentRequest{
				PaymentID: "pay-1", InvoiceID: "inv-1", Amount: 1,
			}); !apperr.IsConflict(err) {
				t.Fatalf("direct allocation accepted stored amount %v: %v", tc.amount, err)
			}
			if _, _, err := svc.AllocatePaymentToOpenInvoices(ctx, "pay-1"); !apperr.IsConflict(err) {
				t.Fatalf("automatic allocation accepted stored amount %v: %v", tc.amount, err)
			}
			if len(finance.allocations) != 0 {
				t.Fatalf("invalid payment created allocations: %+v", finance.allocations)
			}
		})
	}
}

func TestUnappliedPaymentAmountRejectsOverallocatedPayment(t *testing.T) {
	payment := map[string]any{"amount": 10.0, "currency": "USD"}
	if got, err := unappliedPaymentAmount(payment, 7.95); err != nil || got != 2.05 {
		t.Fatalf("unapplied amount = %v, err=%v; want 2.05", got, err)
	}
	for _, applied := range []float64{10.01, -1, math.NaN(), math.Inf(1)} {
		if _, err := unappliedPaymentAmount(payment, applied); !apperr.IsConflict(err) {
			t.Fatalf("applied amount %v should conflict: %v", applied, err)
		}
	}
}

func TestAllocatePaymentRejectsExistingOverallocation(t *testing.T) {
	mock := newCompanyMock()
	mock.Seed("Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"invoice_type": "sales", "status": "sent", "currency": "EUR", "total": 10.0,
		"amount_paid": 0.0, "balance_due": 10.0,
	})
	mock.Seed("Payment", map[string]any{
		"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"payment_type": "receipt", "status": "completed", "currency": "EUR", "amount": 10.0,
	})
	finance := &stubFinanceRepo{
		journalsByKey: map[string]*types.Journal{documentJournalKey("payment", "pay-1"): {}},
		allocations:   []types.InvoiceAllocation{{SourceType: types.AllocationPayment, SourceID: "pay-1", InvoiceID: "old-inv", Amount: 12}},
	}
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.AllocatePayment(ctx, types.AllocatePaymentRequest{
		PaymentID: "pay-1", InvoiceID: "inv-1", Amount: 1,
	}); !apperr.IsConflict(err) {
		t.Fatalf("existing overallocation was accepted: %v", err)
	}
	if len(finance.allocations) != 1 {
		t.Fatalf("new allocation was created: %+v", finance.allocations)
	}
}

func TestAllocationRequestsRejectInvalidDates(t *testing.T) {
	for _, source := range []string{"payment", "credit_note"} {
		t.Run(source, func(t *testing.T) {
			mock := newCompanyMock()
			mock.Seed("Invoice", map[string]any{
				"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
				"invoice_type": "sales", "status": "sent", "currency": "USD", "total": 10.0,
				"amount_paid": 0.0, "balance_due": 10.0,
			})
			finance := &stubFinanceRepo{}
			if source == "payment" {
				mock.Seed("Payment", map[string]any{
					"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
					"payment_type": "receipt", "status": "completed", "currency": "USD", "amount": 10.0,
				})
				finance.journalsByKey = map[string]*types.Journal{documentJournalKey("payment", "pay-1"): {}}
			} else {
				mock.Seed("Invoice", map[string]any{
					"id": "note-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
					"invoice_type": "credit_note", "status": "sent", "currency": "USD", "total": 10.0,
					"amount_paid": 0.0, "balance_due": 10.0,
				})
			}
			svc, ctx := newHookTestService(t, mock, finance)
			var err error
			if source == "payment" {
				_, err = svc.AllocatePayment(ctx, types.AllocatePaymentRequest{
					PaymentID: "pay-1", InvoiceID: "inv-1", Amount: 5, Date: "2026-02-30",
				})
			} else {
				_, err = svc.ApplyCreditNote(ctx, types.ApplyCreditNoteRequest{
					CreditNoteID: "note-1", InvoiceID: "inv-1", Amount: 5, Date: "2026-02-30",
				})
			}
			if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "date") {
				t.Fatalf("invalid allocation date: got %v, want date validation", err)
			}
			if len(finance.allocations) != 0 {
				t.Fatalf("invalid date created allocations: %+v", finance.allocations)
			}
		})
	}
}

func TestAllocationRequestsRejectSubMinorAmounts(t *testing.T) {
	for _, source := range []string{"payment", "credit_note", "return"} {
		t.Run(source, func(t *testing.T) {
			mock := newCompanyMock()
			mock.Seed("Customer", map[string]any{"id": "customer-1", "tenant_id": "t1", "company_id": "c1"})
			mock.Seed("Invoice", map[string]any{
				"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
				"invoice_type": "sales", "status": "sent", "currency": "USD", "total": 10.0,
				"amount_paid": 0.0, "balance_due": 10.0,
			})
			finance := &stubFinanceRepo{}
			switch source {
			case "payment":
				mock.Seed("Payment", map[string]any{
					"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
					"payment_type": "receipt", "status": "completed", "currency": "USD", "amount": 10.0,
				})
				finance.journalsByKey = map[string]*types.Journal{documentJournalKey("payment", "pay-1"): {}}
			case "credit_note":
				mock.Seed("Invoice", map[string]any{
					"id": "note-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
					"invoice_type": "credit_note", "status": "sent", "currency": "USD", "total": 10.0,
					"amount_paid": 0.0, "balance_due": 10.0,
				})
			}
			svc, ctx := newHookTestService(t, mock, finance)
			var err error
			switch source {
			case "payment":
				_, err = svc.AllocatePayment(ctx, types.AllocatePaymentRequest{PaymentID: "pay-1", InvoiceID: "inv-1", Amount: 1.005})
			case "credit_note":
				_, err = svc.ApplyCreditNote(ctx, types.ApplyCreditNoteRequest{CreditNoteID: "note-1", InvoiceID: "inv-1", Amount: 1.005})
			case "return":
				_, err = svc.CreditReturnToAccount(ctx, "customer-1", "inv-1", "return-1", "USD", 1.005)
			}
			if !apperr.IsBadRequest(err) || len(finance.allocations) != 0 {
				t.Fatalf("sub-cent amount: err=%v allocations=%+v", err, finance.allocations)
			}
		})
	}
}

func TestAllocatePaymentRejectsInvoicesThatAreNotOpen(t *testing.T) {
	for _, status := range []string{"", "draft", "paid", "cancelled", "voided", "closed", "pending"} {
		t.Run(status, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			mock.Seed("Payment", map[string]any{
				"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
				"payment_type": "receipt", "status": "completed", "currency": "USD", "amount": 10.0,
			})
			mock.Seed("Invoice", map[string]any{
				"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
				"invoice_type": "sales", "status": status, "currency": "USD", "total": 10.0,
				"amount_paid": 0.0, "balance_due": 10.0,
			})
			finance := &stubFinanceRepo{journalsByKey: map[string]*types.Journal{documentJournalKey("payment", "pay-1"): {}}}
			svc, ctx := newHookTestService(t, mock, finance)
			_, err := svc.AllocatePayment(ctx, types.AllocatePaymentRequest{PaymentID: "pay-1", InvoiceID: "inv-1", Amount: 5})
			if !apperr.IsBadRequest(err) || len(finance.allocations) != 0 {
				t.Fatalf("status %q: err=%v allocations=%+v", status, err, finance.allocations)
			}
		})
	}
}

// A retried request (same idempotency key) gets its allocation back; a
// request without the key applies again, so a source can settle the same
// invoice part now and more later.
func TestAllocationRequestsReplayByKeyAndTopUp(t *testing.T) {
	for _, source := range []string{"payment", "credit_note"} {
		t.Run(source, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			mock.Seed("Invoice", map[string]any{
				"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
				"invoice_type": "sales", "status": "sent", "currency": "USD", "total": 100.0,
				"amount_paid": 0.0, "balance_due": 100.0,
			})
			finance := &stubFinanceRepo{journalsByKey: journaledInvoices("inv-1", "note-1")}
			if source == "payment" {
				mock.Seed("Payment", map[string]any{
					"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
					"payment_type": "receipt", "status": "completed", "currency": "USD", "amount": 100.0,
				})
				finance.journalsByKey[documentJournalKey("payment", "pay-1")] = &types.Journal{}
			} else {
				mock.Seed("Invoice", map[string]any{
					"id": "note-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
					"invoice_type": "credit_note", "status": "sent", "currency": "USD", "total": 100.0,
					"amount_paid": 0.0, "balance_due": 100.0,
				})
			}
			svc, ctx := newHookTestService(t, mock, finance)
			apply := func(amount float64, key, date string) (*types.AllocationResponse, error) {
				if source == "payment" {
					return svc.AllocatePayment(ctx, types.AllocatePaymentRequest{PaymentID: "pay-1", InvoiceID: "inv-1", Amount: amount, IdempotencyKey: key, Date: date})
				}
				return svc.ApplyCreditNote(ctx, types.ApplyCreditNoteRequest{CreditNoteID: "note-1", InvoiceID: "inv-1", Amount: amount, IdempotencyKey: key, Date: date})
			}
			day := time.Now().AddDate(0, 0, -4)
			first, err := apply(40, "k1", day.Format(time.DateOnly))
			if err != nil || first == nil || len(finance.allocations) != 1 {
				t.Fatalf("first application: result = %+v, err = %v, allocations = %d", first, err, len(finance.allocations))
			}
			for _, amount := range []float64{40, 0} {
				replay, err := apply(amount, "k1", "")
				if err != nil || replay == nil || replay.AllocationID != first.AllocationID || len(finance.allocations) != 1 {
					t.Fatalf("replay amount %v: result = %+v, err = %v, allocations = %d", amount, replay, err, len(finance.allocations))
				}
			}
			if replay, err := apply(40, "k1", day.Format(time.DateOnly)); err != nil || replay == nil || replay.AllocationID != first.AllocationID {
				t.Fatalf("same key and date: result = %+v, err = %v", replay, err)
			}
			if _, err := apply(50, "k1", ""); !apperr.IsConflict(err) {
				t.Fatalf("same key, other amount: got %v, want conflict", err)
			}
			if _, err := apply(40, "k1", day.AddDate(0, 0, 1).Format(time.DateOnly)); !apperr.IsConflict(err) {
				t.Fatalf("same key, other date: got %v, want conflict", err)
			}
			// More of the same source onto the same invoice: a second allocation.
			more, err := apply(30, "", "")
			if err != nil || more == nil || more.AllocationID == first.AllocationID || len(finance.allocations) != 2 {
				t.Fatalf("top-up: result = %+v, err = %v, allocations = %d", more, err, len(finance.allocations))
			}
			inv, _ := mock.Get(ctx, "Invoice", "inv-1")
			if got := conv.ToFloat64(inv["balance_due"]); got != 30 {
				t.Fatalf("invoice balance after 40 + 30 = %v, want 30", got)
			}
			// What is left on both sides bounds the next one.
			if _, err := apply(31, "", ""); !apperr.IsBadRequest(err) {
				t.Fatalf("over the invoice balance: got %v, want validation error", err)
			}
		})
	}
}

func TestAllocatePaymentCountsPriorForeignAllocationInBaseCurrency(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Payment", map[string]any{
		"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"payment_type": "receipt", "status": "completed", "currency": "USD", "amount": 100.0,
	})
	for _, inv := range []map[string]any{
		{"id": "inv-foreign", "currency": "EUR", "exchange_rate": 2.0, "status": "paid", "balance_due": 0.0},
		{"id": "inv-base", "currency": "USD", "status": "sent", "balance_due": 90.0},
	} {
		inv["tenant_id"], inv["company_id"], inv["customer_id"] = "t1", "c1", "customer-1"
		inv["invoice_type"] = "sales"
		mock.Seed("Invoice", inv)
	}
	finance := &stubFinanceRepo{
		allocations: []types.InvoiceAllocation{{
			ID: "alloc-1", TenantID: "t1", CompanyID: "c1", SourceType: types.AllocationPayment,
			SourceID: "pay-1", InvoiceID: "inv-foreign", Amount: 10,
		}},
		journalsByKey: map[string]*types.Journal{documentJournalKey("payment", "pay-1"): {}},
	}
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.AllocatePayment(ctx, types.AllocatePaymentRequest{PaymentID: "pay-1", InvoiceID: "inv-base", Amount: 90}); !apperr.IsBadRequest(err) {
		t.Fatalf("overallocating payment: got %v, want validation error", err)
	}
	if len(finance.allocations) != 1 {
		t.Fatalf("overallocated payment: %+v", finance.allocations)
	}
	result, err := svc.AllocatePayment(ctx, types.AllocatePaymentRequest{PaymentID: "pay-1", InvoiceID: "inv-base", Amount: 80})
	if err != nil || result == nil || result.Amount != 80 || len(finance.allocations) != 2 {
		t.Fatalf("remaining base payment: result = %+v, err = %v, allocations = %+v", result, err, finance.allocations)
	}
}

func TestBaseCurrencyPaymentAmountIsNotMultipliedByStoredExchangeRate(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Customer", map[string]any{"id": "customer-1", "tenant_id": "t1", "company_id": "c1"})
	mock.Seed("Payment", map[string]any{
		"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"payment_type": "receipt", "status": "completed", "currency": "USD", "exchange_rate": 2.0, "amount": 10.0,
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"invoice_type": "sales", "status": "sent", "currency": "USD", "total": 20.0,
		"amount_paid": 0.0, "balance_due": 20.0,
	})
	finance := &stubFinanceRepo{journalsByKey: journaledInvoices("inv-1")}
	svc, ctx := newHookTestService(t, mock, finance)
	settled, rest, err := svc.AllocatePaymentToOpenInvoices(ctx, "pay-1")
	if err != nil || len(settled) != 1 || settled[0].Amount != 10 || rest != 0 {
		t.Fatalf("base payment allocation = %+v, rest = %v, err = %v", settled, rest, err)
	}
	if len(finance.allocations) != 1 || finance.allocations[0].Amount != 10 {
		t.Fatalf("base payment allocations = %+v", finance.allocations)
	}
}

// A base-currency payment that covers an invoice's whole base value closes
// it. Converting that value back at a rate below one (1002 JPY is 6.71 USD,
// and 6.71 USD is 1001 JPY) left the last yen open on a settled invoice.
func TestBaseCurrencyPaymentClosesInvoiceInWeakerCurrency(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Customer", map[string]any{"id": "customer-1", "tenant_id": "t1", "company_id": "c1"})
	mock.Seed("Payment", map[string]any{
		"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"payment_type": "receipt", "status": "completed", "currency": "USD", "amount": 10.0,
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"invoice_type": "sales", "status": "sent", "currency": "JPY", "exchange_rate": 0.0067,
		"total": 1002.0, "amount_paid": 0.0, "balance_due": 1002.0,
	})
	finance := &stubFinanceRepo{journalsByKey: journaledInvoices("inv-1")}
	svc, ctx := newHookTestService(t, mock, finance)
	settled, rest, err := svc.AllocatePaymentToOpenInvoices(ctx, "pay-1")
	if err != nil || len(settled) != 1 || settled[0].Amount != 1002 || settled[0].BalanceDue != 0 || rest != 3.29 {
		t.Fatalf("settled = %+v, rest = %v, err = %v; want 1002 JPY settled, nothing due, 3.29 USD left", settled, rest, err)
	}
}

// An old foreign receipt settles a reopened invoice after its month closed:
// the exchange difference is booked today instead of refusing whatever asked
// for the settlement (a new invoice of the customer).
func TestForeignReceiptOfAClosedMonthSettlesToday(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Customer", map[string]any{"id": "customer-1", "tenant_id": "t1", "company_id": "c1"})
	mock.Seed("FiscalPeriod", map[string]any{"id": "jan", "tenant_id": "t1", "company_id": "c1", "name": "Jan",
		"start_date": "2026-01-01", "end_date": "2026-01-31", "status": "closed"})
	mock.Seed("Payment", map[string]any{
		"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1", "paid_at": "2026-01-20",
		"payment_type": "receipt", "status": "completed", "currency": "EUR", "exchange_rate": 1.2, "amount": 100.0,
	})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1", "invoice_number": "INV-1", "invoice_date": "2026-01-10",
		"invoice_type": "sales", "status": "sent", "currency": "EUR", "exchange_rate": 1.1, "total": 100.0, "amount_paid": 0.0, "balance_due": 100.0,
	})
	finance := &stubFinanceRepo{journalsByKey: journaledInvoices("inv-1"),
		accountsByType: map[string]string{"accounts_receivable": "ar", "exchange_gain_loss": "fx"}}
	svc, ctx := newHookTestService(t, mock, finance)
	settled, rest, err := svc.AllocatePaymentToOpenInvoices(ctx, "pay-1")
	if err != nil || len(settled) != 1 || settled[0].Amount != 100 || rest != 0 {
		t.Fatalf("settled = %+v, rest = %v, err = %v", settled, rest, err)
	}
	today := time.Now().UTC().Format(time.DateOnly)
	if got := finance.allocations[0].AllocatedOn.Format(time.DateOnly); got != today {
		t.Fatalf("allocated on %s, want %s", got, today)
	}
	if len(finance.journals) != 1 || finance.journals[0].JournalDate.Format(time.DateOnly) != today {
		t.Fatalf("exchange journals = %+v, want one dated %s", finance.journals, today)
	}
}

func TestAllocatePaymentToOpenInvoicesRequiresExistingParty(t *testing.T) {
	for _, tc := range []struct {
		name, paymentType, partyField string
	}{
		{name: "customer receipt", paymentType: "receipt", partyField: "customer_id"},
		{name: "supplier disbursement", paymentType: "disbursement", partyField: "supplier_id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			payment := map[string]any{
				"id": "pay-1", "tenant_id": "t1", "company_id": "c1",
				"payment_type": tc.paymentType, "status": "completed", "currency": "USD", "amount": 10.0,
			}
			payment[tc.partyField] = "missing-party"
			mock.Seed("Payment", payment)
			svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
			if _, _, err := svc.AllocatePaymentToOpenInvoices(ctx, "pay-1"); !apperr.IsNotFound(err) {
				t.Fatalf("missing party allocation: got %v, want not found", err)
			}
		})
	}
}

func TestSupplierDisbursementAllocatesOpenBill(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Vendor", map[string]any{"id": "vendor-1", "tenant_id": "t1", "company_id": "c1"})
	mock.Seed("Payment", map[string]any{
		"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "supplier_id": "vendor-1",
		"payment_type": "disbursement", "status": "completed", "currency": "USD", "amount": 10.0,
	})
	mock.Seed("Invoice", map[string]any{
		"id": "bill-1", "tenant_id": "t1", "company_id": "c1", "supplier_id": "vendor-1",
		"invoice_type": "purchase", "status": "sent", "currency": "USD", "amount_paid": 0.0, "balance_due": 10.0,
	})
	finance := &stubFinanceRepo{journalsByKey: journaledInvoices("bill-1")}
	svc, ctx := newHookTestService(t, mock, finance)
	settled, remaining, err := svc.AllocatePaymentToOpenInvoices(ctx, "pay-1")
	if err != nil || len(settled) != 1 || settled[0].Amount != 10 || remaining != 0 {
		t.Fatalf("supplier allocation = %+v, remaining=%v, err=%v", settled, remaining, err)
	}
}

func TestPostAllocationFXRequiresForeignDocumentRates(t *testing.T) {
	for _, tc := range []struct {
		name      string
		invoiceFX any
		paymentFX any
	}{
		{name: "invoice missing rate", paymentFX: 2.0},
		{name: "payment missing rate", invoiceFX: 2.0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			svc, ctx := newHookTestService(t, mock, &stubFinanceRepo{})
			inv := map[string]any{"invoice_number": "INV-1", "currency": "EUR", "exchange_rate": tc.invoiceFX}
			payment := map[string]any{"currency": "EUR", "exchange_rate": tc.paymentFX}
			err := svc.postAllocationFX(ctx, "t1", "c1", &types.InvoiceAllocation{Amount: 10}, inv, payment, "customer-1", "")
			if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "exchange rate") {
				t.Fatalf("missing foreign rate: got %v, want exchange-rate validation", err)
			}
		})
	}
}

func TestCreditReturnToAccountRejectsInvalidAmount(t *testing.T) {
	for _, amount := range []float64{-1, 0, 0.00001, math.NaN(), math.Inf(1)} {
		svc, ctx := newInvoicePricingService(t)
		if _, err := svc.CreditReturnToAccount(ctx, "customer-1", "invoice-1", "return-1", "USD", amount); !apperr.IsBadRequest(err) {
			t.Fatalf("return credit amount %v: got %v, want validation error", amount, err)
		}
	}
}

func TestCreditReturnToAccountDoesNotApplySameReturnTwice(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Customer", map[string]any{"id": "customer-1", "tenant_id": "t1", "company_id": "c1"})
	mock.Seed("Invoice", map[string]any{
		"id": "original", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"invoice_type": "sales", "status": "paid", "currency": "USD", "balance_due": 0.0,
	})
	mock.Seed("Invoice", map[string]any{
		"id": "other", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"invoice_type": "sales", "status": "sent", "currency": "USD", "balance_due": 10.0,
	})
	finance := &stubFinanceRepo{allocations: []types.InvoiceAllocation{{
		ID: "alloc-1", TenantID: "t1", CompanyID: "c1", InvoiceID: "original",
		SourceType: types.AllocationReturn, SourceID: "return-1", Amount: 10,
	}}}
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.CreditReturnToAccount(ctx, "customer-1", "original", "return-1", "USD", 10); err != nil {
		t.Fatal(err)
	}
	if len(finance.allocations) != 1 {
		t.Fatalf("replayed return created %d allocations, want 1", len(finance.allocations))
	}
	if _, err := svc.CreditReturnToAccount(ctx, "customer-1", "original", "return-1", "USD", 9); !apperr.IsConflict(err) {
		t.Fatalf("changed return amount: got %v, want conflict", err)
	}
}

func TestCreditReturnToAccountRejectsDifferentInvoiceCurrency(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Customer", map[string]any{"id": "customer-1", "tenant_id": "t1", "company_id": "c1"})
	mock.Seed("Invoice", map[string]any{
		"id": "original", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"invoice_type": "sales", "status": "paid", "currency": "USD", "balance_due": 0.0,
	})
	mock.Seed("Invoice", map[string]any{
		"id": "foreign", "tenant_id": "t1", "company_id": "c1", "customer_id": "customer-1",
		"invoice_type": "sales", "status": "sent", "currency": "EUR", "exchange_rate": 2.0,
		"balance_due": 10.0,
	})
	finance := &stubFinanceRepo{}
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.CreditReturnToAccount(ctx, "customer-1", "original", "return-1", "USD", 10); !apperr.IsBadRequest(err) {
		t.Fatalf("cross-currency return credit: got %v, want validation error", err)
	}
	if len(finance.allocations) != 0 {
		t.Fatalf("cross-currency return created allocations: %+v", finance.allocations)
	}
}
