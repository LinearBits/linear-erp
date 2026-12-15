package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/testutil/authztest"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestPaymentInvoiceRateRejectsMalformedStoredRate(t *testing.T) {
	fx := documentFX{Currency: "USD", Base: "EGP", Rate: 50, Foreign: true}
	for _, tc := range []struct {
		name string
		rate any
	}{
		{"invalid", "unknown"},
		{"nonfinite", math.NaN()},
		{"infinite", math.Inf(1)},
		{"negative", -2.0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if rate, err := paymentInvoiceRate(fx, map[string]any{"currency": "USD", "exchange_rate": tc.rate}); err == nil {
				t.Fatalf("invalid stored rate %v returned %v", tc.rate, rate)
			}
		})
	}
	for _, tc := range []struct {
		rate any
		want float64
	}{
		{nil, 50},
		{0.0, 50},
		{40.0, 40},
	} {
		rate, err := paymentInvoiceRate(fx, map[string]any{"currency": "USD", "exchange_rate": tc.rate})
		if err != nil || rate != tc.want {
			t.Fatalf("stored rate %v returned %v, err %v; want %v", tc.rate, rate, err, tc.want)
		}
	}
}

func TestProcessPaymentAccountingRejectsMalformedInvoiceAmountPaid(t *testing.T) {
	for _, amountPaid := range []any{"unknown", math.NaN(), -5.0} {
		mock := testutil.NewMockEntityRepository()
		seedFXCompany(mock)
		mock.Seed("Invoice", map[string]any{
			"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1",
			"invoice_type": "sales", "status": "sent", "currency": "USD", "exchange_rate": 48.0,
			"total": 100.0, "amount_paid": amountPaid, "balance_due": 100.0,
		})
		mock.Seed("Payment", map[string]any{
			"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-1",
			"status": "completed", "amount": 100.0, "currency": "USD", "payment_method": "bank_transfer",
			"direction": "inbound", "reference_type": "invoice", "reference_id": "inv-1", "paid_at": "2026-09-20T10:00:00Z",
		})
		finance := &stubFinanceRepo{accountsByType: map[string]string{
			"bank": "bank", "accounts_receivable": "ar", "exchange_gain_loss": "fx",
		}, journalsByKey: journaledInvoices("inv-1")}
		svc, ctx := newHookTestService(t, mock, finance)
		if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-1"}); err == nil {
			t.Fatalf("payment accepted malformed invoice amount_paid %v", amountPaid)
		}
		if len(finance.createdEntries) != 0 {
			t.Fatalf("payment posted journal for malformed invoice amount_paid %v", amountPaid)
		}
	}
}

type allowAllAuthz struct{ authztest.DenyAll }

func (allowAllAuthz) CheckPermission(context.Context, string, string) error { return nil }

type fakeBudgeting struct {
	plugincaps.BudgetingPort
	res  plugincaps.BudgetCheckResult
	err  error
	reqs []plugincaps.BudgetCheckRequest
}

func (f *fakeBudgeting) CheckBudget(_ context.Context, req plugincaps.BudgetCheckRequest) (plugincaps.BudgetCheckResult, error) {
	f.reqs = append(f.reqs, req)
	return f.res, f.err
}

func seedFXCompany(mock *testutil.MockEntityRepository) {
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP"})
	for _, r := range []map[string]any{
		{"id": "r1", "from_currency": "USD", "to_currency": "EGP", "rate": 48.0, "effective_date": "2026-08-01"},
		{"id": "r2", "from_currency": "EGP", "to_currency": "USD", "rate": 0.02, "effective_date": "2026-08-15"},
		{"id": "r3", "from_currency": "USD", "to_currency": "EGP", "rate": 55.0, "effective_date": "2026-09-10"},
	} {
		r["tenant_id"], r["company_id"] = "t1", "c1"
		mock.Seed("ExchangeRate", r)
	}
}

func entriesByAccount(entries []types.TransactionLedger) map[string]float64 {
	out := map[string]float64{}
	for _, e := range entries {
		out[e.AccountID] += e.Debit - e.Credit
	}
	return out
}

func assertBalanced(t *testing.T, entries []types.TransactionLedger) {
	t.Helper()
	var sum float64
	for _, e := range entries {
		sum += e.Debit - e.Credit
	}
	if math.Abs(sum) > 1e-9 {
		t.Fatalf("journal not balanced by %v: %+v", sum, entries)
	}
}

func TestProcessInvoiceAccounting_ForeignCurrencyPostsInBaseAtDocumentDateRate(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("Invoice", map[string]any{"id": "inv-usd", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-USD",
		"invoice_type": "sales", "status": "sent", "currency": "usd", "total": 110.0, "tax": 10.0, "invoice_date": "2026-09-01"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"accounts_receivable": "ar", "sales_revenue": "rev", "sales_tax_payable": "vat"}}
	svc, ctx := newHookTestService(t, mock, finance)

	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "inv-usd"}); err != nil {
		t.Fatal(err)
	}
	// Latest rate on or before 2026-09-01 is the inverted EGP/USD 0.02 of
	// 2026-08-15 (50), not the 48 of August 1st nor the 55 dated after.
	got := entriesByAccount(finance.createdEntries)
	if got["ar"] != 5500 || got["rev"] != -5000 || got["vat"] != -500 {
		t.Fatalf("ledger = %+v", got)
	}
	if !strings.Contains(finance.createdJournal.Notes, "USD at 50 EGP per USD") {
		t.Fatalf("journal notes = %q", finance.createdJournal.Notes)
	}
	inv, _ := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "inv-usd")
	if inv["exchange_rate"] != 50.0 || inv["total"] != 110.0 {
		t.Fatalf("invoice must keep its amounts and record the rate: %+v", inv)
	}
}

func TestProcessInvoiceAccounting_ForeignCurrencyWithoutRateIsRefused(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("Invoice", map[string]any{"id": "inv-eur", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-EUR",
		"invoice_type": "sales", "status": "sent", "currency": "EUR", "total": 100.0, "invoice_date": "2026-09-01"})
	mock.Seed("Invoice", map[string]any{"id": "inv-old", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-OLD",
		"invoice_type": "sales", "status": "sent", "currency": "USD", "total": 100.0, "invoice_date": "2026-07-01"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"accounts_receivable": "ar", "sales_revenue": "rev"}}
	svc, ctx := newHookTestService(t, mock, finance)

	for _, id := range []string{"inv-eur", "inv-old"} {
		_, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: id})
		if err == nil || !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "Exchange Rates") {
			t.Fatalf("%s: want a validation error pointing at Exchange Rates, got %v", id, err)
		}
	}
	if finance.createdJournal != nil {
		t.Fatal("nothing may be posted without a rate")
	}
}

func TestProcessInvoiceAccounting_BaseCurrencyPostsAtFaceValue(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("Invoice", map[string]any{"id": "inv-egp", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-EGP",
		"invoice_type": "sales", "status": "sent", "currency": "EGP", "total": 100.0, "invoice_date": "2026-09-01"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"accounts_receivable": "ar", "sales_revenue": "rev"}}
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "inv-egp"}); err != nil {
		t.Fatal(err)
	}
	if got := entriesByAccount(finance.createdEntries); got["ar"] != 100 {
		t.Fatalf("ledger = %+v", got)
	}
	inv, _ := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "inv-egp")
	if v, ok := inv["exchange_rate"]; ok && v != nil {
		t.Fatalf("base-currency invoice must not record a rate: %v", v)
	}
}

func TestProcessPaymentAccounting_ForeignPaymentPostsRealizedExchangeDifference(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("Invoice", map[string]any{"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1",
		"invoice_type": "sales", "status": "sent", "currency": "USD", "exchange_rate": 48.0, "total": 100.0, "balance_due": 100.0})
	mock.Seed("Invoice", map[string]any{"id": "inv-eur", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-2",
		"invoice_type": "sales", "status": "sent", "currency": "EUR", "total": 100.0, "balance_due": 100.0})
	mock.Seed("Payment", map[string]any{"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-1",
		"status": "completed", "amount": 100.0, "currency": "USD", "payment_method": "bank_transfer", "direction": "inbound",
		"reference_type": "invoice", "reference_id": "inv-1", "paid_at": "2026-09-20T10:00:00Z"})
	mock.Seed("Payment", map[string]any{"id": "pay-2", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-2",
		"status": "completed", "amount": 100.0, "currency": "USD", "payment_method": "bank_transfer", "direction": "inbound",
		"reference_type": "invoice", "reference_id": "inv-eur", "paid_at": "2026-09-20T10:00:00Z"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"bank": "bank", "accounts_receivable": "ar", "exchange_gain_loss": "fx"},
		journalsByKey: journaledInvoices("inv-1", "inv-eur")}
	svc, ctx := newHookTestService(t, mock, finance)

	if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-1"}); err != nil {
		t.Fatal(err)
	}
	// Cash at the 2026-09-10 rate (55), receivable relieved at the invoice's 48.
	got := entriesByAccount(finance.createdEntries)
	if got["bank"] != 5500 || got["ar"] != -4800 || got["fx"] != -700 {
		t.Fatalf("ledger = %+v", got)
	}
	assertBalanced(t, finance.createdEntries)
	pay, _ := crud.NewCRUDPort(mock).Get(ctx, "Payment", "pay-1")
	if pay["exchange_rate"] != 55.0 {
		t.Fatalf("payment rate not recorded: %+v", pay)
	}
	inv, _ := crud.NewCRUDPort(mock).Get(ctx, "Invoice", "inv-1")
	if inv["balance_due"] != 0.0 {
		t.Fatalf("invoice balance is kept in invoice currency: %+v", inv)
	}

	_, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-2"})
	if err == nil || !strings.Contains(err.Error(), "does not match the invoice currency") {
		t.Fatalf("a USD payment on a EUR invoice must be refused, got %v", err)
	}
}

// A document dated just after the company's midnight is journaled on the new
// day, so it converts at the rate dated that day, not at the UTC day's.
func TestForeignDocumentsConvertAtTheRateOfTheJournalDay(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "EGP", "timezone": "Africa/Cairo"})
	for _, r := range []map[string]any{
		{"id": "r1", "rate": 48.0, "effective_date": "2026-09-10"},
		{"id": "r2", "rate": 55.0, "effective_date": "2026-09-11"},
	} {
		r["tenant_id"], r["company_id"], r["from_currency"], r["to_currency"] = "t1", "c1", "USD", "EGP"
		mock.Seed("ExchangeRate", r)
	}
	// 21:30 UTC on the 10th is 00:30 on the 11th in Cairo.
	const justAfterMidnight = "2026-09-10T21:30:00Z"
	mock.Seed("Invoice", map[string]any{"id": "inv-usd", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-USD",
		"invoice_type": "sales", "status": "sent", "currency": "USD", "total": 100.0, "balance_due": 100.0, "invoice_date": justAfterMidnight})
	mock.Seed("Payment", map[string]any{"id": "pay-1", "tenant_id": "t1", "company_id": "c1", "payment_number": "PAY-1",
		"status": "completed", "amount": 100.0, "currency": "USD", "payment_method": "bank_transfer", "direction": "inbound",
		"reference_type": "invoice", "reference_id": "inv-usd", "paid_at": justAfterMidnight})
	finance := &stubFinanceRepo{accountsByType: map[string]string{
		"accounts_receivable": "ar", "sales_revenue": "rev", "bank": "bank", "exchange_gain_loss": "fx",
	}}
	svc, ctx := newHookTestService(t, mock, finance)

	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "inv-usd"}); err != nil {
		t.Fatal(err)
	}
	if day := finance.createdJournal.JournalDate.Format(time.DateOnly); day != "2026-09-11" {
		t.Fatalf("invoice journal dated %s, want the company's day 2026-09-11", day)
	}
	if got := entriesByAccount(finance.createdEntries); got["ar"] != 5500 {
		t.Fatalf("invoice converted at the previous day's rate: %+v", got)
	}

	finance.createdEntries = nil
	finance.journalsByKey = journaledInvoices("inv-usd")
	if _, err := svc.ProcessPaymentAccounting(ctx, types.ProcessPaymentAccountingRequest{PaymentID: "pay-1"}); err != nil {
		t.Fatal(err)
	}
	if got := entriesByAccount(finance.createdEntries); got["bank"] != 5500 {
		t.Fatalf("payment converted at the previous day's rate: %+v", got)
	}
}

func TestMatchBillToReceipt(t *testing.T) {
	acc := receiptAccrual{Total: 1500, Decimals: 2, Lines: []receiptAccrualLine{
		{Key: "p1|", Qty: 10, Value: 1000},
		{Key: "p2|red", Qty: 2, Value: 300},
		{Key: "p2|blue", Qty: 2, Value: 200},
	}}
	cases := []struct {
		name               string
		lines, prior       []billLine
		relieved, nonStock float64
		unreceived         int
	}{
		{"exact product", []billLine{{Key: "p1|", Qty: 10, Value: 1050}}, nil, 1000, 0, 0},
		{"partial bill relieves its share only", []billLine{{Key: "p1|", Qty: 4, Value: 400}}, nil, 400, 0, 0},
		{"billed beyond received", []billLine{{Key: "p1|", Qty: 12, Value: 1200}}, nil, 1000, 0, 1},
		{"same product on two lines shares the received quantity", []billLine{{Key: "p1|", Qty: 6, Value: 600}, {Key: "p1|", Qty: 4, Value: 400}}, nil, 1000, 0, 0},
		{"variant match", []billLine{{Key: "p2|red", Qty: 2, Value: 310}}, nil, 300, 0, 0},
		{"no variant on the bill matches any variant", []billLine{{Key: "p2|", Qty: 3, Value: 400}}, nil, 350, 0, 0},
		{"prior bills consumed their share", []billLine{{Key: "p1|", Qty: 6, Value: 600}}, []billLine{{Key: "p1|", Qty: 4}}, 600, 0, 0},
		{"already billed", []billLine{{Key: "p1|", Qty: 1, Value: 100}}, []billLine{{Key: "p1|", Qty: 10}}, 0, 0, 1},
		{"lines without a product are non-stock", []billLine{{Key: "line:Freight|", Qty: 1, Value: 20}}, nil, 0, 20, 0},
		{"product never received", []billLine{{Key: "p9|", Qty: 1, Value: 5}}, nil, 0, 0, 1},
	}
	for _, tc := range cases {
		relieved, nonStock, unreceived := matchBillToReceipt(tc.lines, acc, tc.prior)
		if relieved != tc.relieved || nonStock != tc.nonStock || len(unreceived) != tc.unreceived {
			t.Fatalf("%s: relieved=%v nonStock=%v unreceived=%v, want %v/%v/%d", tc.name, relieved, nonStock, unreceived, tc.relieved, tc.nonStock, tc.unreceived)
		}
	}
	// A free line was booked at nothing: the accrual is all the costed line's.
	if got := allocateReceiptValue(10, []float64{100, 1}, []float64{0, 10}, 2); got[0] != 0 || got[1] != 10 {
		t.Fatalf("a free line took a share of the accrual: %v", got)
	}
	if got := allocateReceiptValue(1000, []float64{10, 5}, []float64{50, 100}, 2); got[0] != 500 || got[1] != 500 {
		t.Fatalf("allocation by cost: %v", got)
	}
}

func seedAccruedPO(mock *testutil.MockEntityRepository) {
	mock.Seed("PurchaseOrder", map[string]any{"id": "po-1", "tenant_id": "t1", "company_id": "c1", "currency": "USD"})
	mock.Seed("PurchaseOrderItem", map[string]any{"id": "poi-1", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-1",
		"product_id": "p1", "quantity": 10.0, "received_quantity": 10.0, "unit_price": 100.0})
	mock.Seed("GoodsReceipt", map[string]any{"id": "gr-1", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-1",
		"status": "received", "items": []any{map[string]any{"product_id": "p1", "quantity": 10.0}}})
}

func accruedPOFinance() *stubFinanceRepo {
	return &stubFinanceRepo{
		accountsByType: map[string]string{
			"accounts_payable": "ap", "input_tax": "vat-in", "purchase_price_variance": "ppv", "general_expense": "pur",
			plugincaps.GoodsReceivedNotInvoicedAccount: "grni",
		},
		journalsByKey: map[string]*types.Journal{
			plugincaps.GoodsReceiptJournalKey("gr-1"): {BaseModel: store.BaseModel{ID: "j-rcv"}, TotalDebit: 1000},
		},
	}
}

func assertLedger(t *testing.T, entries []types.TransactionLedger, want map[string]float64) {
	t.Helper()
	got := entriesByAccount(entries)
	for k := range got {
		if _, ok := want[k]; !ok && math.Abs(got[k]) > 1e-9 {
			t.Fatalf("ledger = %+v, want %+v", got, want)
		}
	}
	for k, v := range want {
		if math.Abs(got[k]-v) > 1e-9 {
			t.Fatalf("ledger = %+v, want %+v", got, want)
		}
	}
	assertBalanced(t, entries)
}

// A bill for received goods clears goods received not invoiced at the
// receipt value; the price difference goes to PPV, freight to purchases, tax
// to input tax, and AP takes the bill total.
func TestProcessInvoiceAccounting_BillClearsGRNIAndPostsPriceVariance(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedAccruedPO(mock)
	mock.Seed("Invoice", map[string]any{"id": "bill-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-1",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "purchase_order_id": "po-1",
		"total": 1177.0, "tax": 107.0, "invoice_date": "2026-09-01",
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 10.0, "unit_price": 105.0, "subtotal": 1050.0},
			map[string]any{"product_name": "Freight", "quantity": 1.0, "unit_price": 20.0},
		}})
	finance := accruedPOFinance()
	svc, ctx := newHookTestService(t, mock, finance)
	budget := &fakeBudgeting{res: plugincaps.BudgetCheckResult{Warnings: []string{"Budget \"Stock\" exceeded"}}}
	svc.budgeting = budget

	_, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-1"})
	if err != nil {
		t.Fatal(err)
	}
	assertLedger(t, finance.createdEntries, map[string]float64{"grni": 1000, "pur": 20, "ppv": 50, "vat-in": 107, "ap": -1177})
	// The order was checked when approved and the goods reached the ledger
	// when received: only the freight the bill expenses is checked.
	if len(budget.reqs) != 1 || budget.reqs[0].Amount != 20 || budget.reqs[0].AccountID != "pur" {
		t.Fatalf("budget checks of a receipt's bill = %+v, want the 20 of freight only", budget.reqs)
	}
}

// A second bill for the same order clears only what the first left open, and
// billing more than was received is refused.
func TestProcessInvoiceAccounting_PartialBillsClearTheirShareOnce(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedAccruedPO(mock)
	mock.Seed("Invoice", map[string]any{"id": "bill-2", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-2",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "purchase_order_id": "po-1",
		"total": 550.0, "tax": 50.0, "invoice_date": "2026-09-01",
		"items": []any{map[string]any{"product_id": "p1", "quantity": 5.0, "unit_price": 100.0}}})
	mock.Seed("Invoice", map[string]any{"id": "bill-4", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-4",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "purchase_order_id": "po-1",
		"total": 550.0, "tax": 0.0, "invoice_date": "2026-09-02",
		"items": []any{map[string]any{"product_id": "p1", "quantity": 5.0, "unit_price": 110.0}}})
	mock.Seed("Invoice", map[string]any{"id": "bill-5", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-5",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "purchase_order_id": "po-1",
		"total": 100.0, "tax": 0.0, "invoice_date": "2026-09-03",
		"items": []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 100.0}}})
	finance := accruedPOFinance()
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-2"}); err != nil {
		t.Fatal(err)
	}
	assertLedger(t, finance.createdEntries, map[string]float64{"grni": 500, "vat-in": 50, "ap": -550})

	finance.journalsByKey["invoice:bill-2"] = &types.Journal{BaseModel: store.BaseModel{ID: "j-bill-2"}}
	finance.createdEntries = nil
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-4"}); err != nil {
		t.Fatal(err)
	}
	assertLedger(t, finance.createdEntries, map[string]float64{"grni": 500, "ppv": 50, "ap": -550})

	finance.journalsByKey["invoice:bill-4"] = &types.Journal{BaseModel: store.BaseModel{ID: "j-bill-4"}}
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-5"}); !apperr.IsBadRequest(err) {
		t.Fatalf("billing received goods a second time: want a validation error, got %v", err)
	}
}

// Stock bills need received goods: a bill naming an unposted goods receipt,
// a product the receipt does not have, or an order with nothing received is
// refused. A bill for services posts Dr purchases / Cr AP.
func TestProcessInvoiceAccounting_StockBillsNeedReceivedGoods(t *testing.T) {
	cases := []struct {
		name    string
		invoice map[string]any
		want    string
	}{
		{"unposted goods receipt", map[string]any{"goods_receipt_id": "gr-x",
			"items": []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0}}}, "is not posted"},
		{"product not received", map[string]any{"purchase_order_id": "po-1",
			"items": []any{map[string]any{"product_id": "p9", "quantity": 1.0, "unit_price": 10.0}}}, "than was received"},
		{"received goods billed without lines", map[string]any{"purchase_order_id": "po-1"}, "list the billed lines"},
		{"order with nothing received", map[string]any{"purchase_order_id": "po-9",
			"items": []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0}}}, "nothing has been received"},
		{"product lines with no receipt", map[string]any{
			"items": []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0}}}, "have not been received"},
	}
	for _, tc := range cases {
		mock := testutil.NewMockEntityRepository()
		seedAccruedPO(mock)
		inv := map[string]any{"id": "bill-x", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-X",
			"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "total": 10.0, "invoice_date": "2026-09-01"}
		for k, v := range tc.invoice {
			inv[k] = v
		}
		mock.Seed("Invoice", inv)
		svc, ctx := newHookTestService(t, mock, accruedPOFinance())
		if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-x"}); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: want a validation error containing %q, got %v", tc.name, tc.want, err)
		}
	}

	mock := testutil.NewMockEntityRepository()
	mock.Seed("Invoice", map[string]any{"id": "bill-svc", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-SVC",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "purchase_order_id": "po-9", "total": 110.0, "tax": 10.0,
		"invoice_date": "2026-09-01", "items": []any{map[string]any{"description": "Cleaning", "quantity": 1.0, "unit_price": 100.0}}})
	finance := accruedPOFinance()
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-svc"}); err != nil {
		t.Fatal(err)
	}
	assertLedger(t, finance.createdEntries, map[string]float64{"pur": 100, "vat-in": 10, "ap": -110})
}

func TestProcessInvoiceAccounting_ZeroCostReceiptCanBeBilled(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("PurchaseOrder", map[string]any{"id": "po-free", "tenant_id": "t1", "company_id": "c1"})
	mock.Seed("GoodsReceipt", map[string]any{"id": "gr-free", "tenant_id": "t1", "company_id": "c1", "purchase_order_id": "po-free",
		"status": "received", "items": []any{map[string]any{"product_id": "p1", "quantity": 2.0, "unit_cost": 0.0}}})
	mock.Seed("Invoice", map[string]any{"id": "bill-free", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-FREE",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "goods_receipt_id": "gr-free",
		"total": 40.0, "invoice_date": "2026-09-01",
		"items": []any{map[string]any{"product_id": "p1", "quantity": 2.0, "unit_price": 20.0, "discount_amount": 0.0}}})
	finance := &stubFinanceRepo{accountsByType: map[string]string{
		"accounts_payable": "ap", "purchase_price_variance": "ppv", "general_expense": "pur",
		plugincaps.GoodsReceivedNotInvoicedAccount: "grni",
	}}
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-free"}); err != nil {
		t.Fatal(err)
	}
	assertLedger(t, finance.createdEntries, map[string]float64{"ppv": 40, "ap": -40})

	lines, err := billLinesFromItems([]any{map[string]any{
		"product_id": "p1", "quantity": 2.0, "unit_price": 20.0, "discount_amount": 10.0,
	}}, documentFX{Rate: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].Value != 30 {
		t.Fatalf("bill line value = %+v, want 30 after discount_amount", lines)
	}
}

func TestAllocatePaymentToOpenInvoices_BaseSettlementClosesForeignInvoice(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1"})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-usd", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-USD",
		"invoice_type": "sales", "status": "sent", "customer_id": "cust-1",
		"currency": "USD", "exchange_rate": 2.0, "total": 100.0, "balance_due": 100.0, "amount_paid": 0.0,
	})
	mock.Seed("Payment", map[string]any{
		"id": "pay-set", "tenant_id": "t1", "company_id": "c1", "payment_type": "customer_settlement",
		"status": "completed", "customer_id": "cust-1", "amount": 200.0, "currency": "EGP", "exchange_rate": 1.0,
		"payment_method": "cash",
	})
	finance := &stubFinanceRepo{
		accountsByType: map[string]string{"accounts_receivable": "ar", "sales_revenue": "rev", "exchange_gain_loss": "fx"},
		journalsByKey:  journaledInvoices("inv-usd"),
	}
	svc, ctx := newHookTestService(t, mock, finance)
	settled, rest, err := svc.AllocatePaymentToOpenInvoices(ctx, "pay-set")
	if err != nil {
		t.Fatal(err)
	}
	if rest != 0 || len(settled) != 1 || settled[0].Amount != 100 || settled[0].InvoiceID != "inv-usd" {
		t.Fatalf("settled = %+v rest = %v", settled, rest)
	}
	inv, err := mock.Get(ctx, "Invoice", "inv-usd")
	if err != nil {
		t.Fatal(err)
	}
	if inv["balance_due"] != 0.0 {
		t.Fatalf("balance_due = %v, want 0", inv["balance_due"])
	}
	if len(finance.allocations) != 1 || finance.allocations[0].Amount != 100 {
		t.Fatalf("allocations = %+v", finance.allocations)
	}
}

func TestAllocatePaymentToOpenInvoicesRejectsMalformedForeignBalance(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1"})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-usd", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-USD",
		"invoice_type": "sales", "status": "sent", "customer_id": "cust-1",
		"currency": "USD", "exchange_rate": 2.0, "total": 100.0, "balance_due": "unknown", "amount_paid": 0.0,
	})
	mock.Seed("Payment", map[string]any{
		"id": "pay-set", "tenant_id": "t1", "company_id": "c1", "payment_type": "customer_settlement",
		"status": "completed", "customer_id": "cust-1", "amount": 200.0, "currency": "EGP",
		"payment_method": "cash",
	})
	finance := &stubFinanceRepo{accountsByType: map[string]string{
		"accounts_receivable": "ar", "sales_revenue": "rev", "exchange_gain_loss": "fx",
	}, journalsByKey: journaledInvoices("inv-usd")}
	svc, ctx := newHookTestService(t, mock, finance)
	if _, _, err := svc.AllocatePaymentToOpenInvoices(ctx, "pay-set"); err == nil {
		t.Fatal("malformed invoice balance was skipped during base-currency settlement")
	}
	if len(finance.allocations) != 0 {
		t.Fatalf("malformed invoice received allocations: %+v", finance.allocations)
	}
}

func TestAllocatePaymentToOpenInvoices_DoesNotSpendMoreBaseThanAvailable(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedFXCompany(mock)
	mock.Seed("ExchangeRate", map[string]any{
		"id": "r-jpy", "tenant_id": "t1", "company_id": "c1", "from_currency": "JPY", "to_currency": "EGP",
		"rate": 0.02, "effective_date": "2026-09-10",
	})
	mock.Seed("Customer", map[string]any{"id": "cust-1", "tenant_id": "t1", "company_id": "c1"})
	mock.Seed("Invoice", map[string]any{
		"id": "inv-jpy", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-JPY",
		"invoice_type": "sales", "status": "sent", "customer_id": "cust-1",
		"currency": "JPY", "exchange_rate": 0.02, "total": 2.0, "balance_due": 2.0, "amount_paid": 0.0,
	})
	mock.Seed("Payment", map[string]any{
		"id": "pay-cent", "tenant_id": "t1", "company_id": "c1", "payment_type": "customer_settlement",
		"status": "completed", "customer_id": "cust-1", "amount": 0.01, "currency": "EGP", "exchange_rate": 1.0,
		"payment_method": "cash",
	})
	finance := &stubFinanceRepo{
		accountsByType: map[string]string{"accounts_receivable": "ar", "sales_revenue": "rev", "exchange_gain_loss": "fx"},
		journalsByKey:  journaledInvoices("inv-jpy"),
	}
	svc, ctx := newHookTestService(t, mock, finance)
	settled, rest, err := svc.AllocatePaymentToOpenInvoices(ctx, "pay-cent")
	if err != nil {
		t.Fatal(err)
	}
	if len(settled) != 0 || rest != 0.01 || len(finance.allocations) != 0 {
		t.Fatalf("settled = %+v rest = %v allocations = %+v", settled, rest, finance.allocations)
	}
	if _, err := mock.Update(ctx, "Payment", "pay-cent", map[string]any{"amount": 0.03}); err != nil {
		t.Fatal(err)
	}
	settled, rest, err = svc.AllocatePaymentToOpenInvoices(ctx, "pay-cent")
	if err != nil {
		t.Fatal(err)
	}
	if len(settled) != 1 || settled[0].Amount != 1 || rest != 0.01 || len(finance.allocations) != 1 {
		t.Fatalf("partial settlement = %+v rest = %v allocations = %+v", settled, rest, finance.allocations)
	}
}

func TestAllocatedBaseRejectsMissingOrOutOfCompanyInvoice(t *testing.T) {
	for _, tc := range []struct {
		name       string
		invoiceRow map[string]any
	}{
		{name: "missing"},
		{name: "other company", invoiceRow: map[string]any{
			"id": "inv-prior", "tenant_id": "t1", "company_id": "c2", "currency": "USD", "exchange_rate": 2.0,
		}},
		{name: "other tenant", invoiceRow: map[string]any{
			"id": "inv-prior", "tenant_id": "t2", "company_id": "c1", "currency": "USD", "exchange_rate": 2.0,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mock := testutil.NewMockEntityRepository()
			if tc.invoiceRow != nil {
				mock.Seed("Invoice", tc.invoiceRow)
			}
			finance := &stubFinanceRepo{allocations: []types.InvoiceAllocation{{
				SourceType: types.AllocationPayment, SourceID: "pay-1", InvoiceID: "inv-prior", Amount: 10,
			}}}
			svc, ctx := newHookTestService(t, mock, finance)
			if total, err := svc.allocatedBase(ctx, "t1", "c1", "pay-1", "EGP"); total != 0 || !apperr.IsNotFound(err) {
				t.Fatalf("allocated base = %v, %v, want invoice not found", total, err)
			}
		})
	}
}

// A bill for goods or services not received into stock is checked against
// the general expense account it posts to; block mode refuses it.
func TestProcessInvoiceAccounting_BudgetBlockRefusesTheBill(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Invoice", map[string]any{"id": "bill-3", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-3",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "total": 100.0, "invoice_date": "2026-09-01"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"accounts_payable": "ap", "general_expense": "pur"}}
	svc, ctx := newHookTestService(t, mock, finance)
	budget := &fakeBudgeting{err: apperr.Validation("Budget \"Ops\" exceeded")}
	svc.budgeting = budget
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-3"}); err == nil || !apperr.IsBadRequest(err) {
		t.Fatalf("block mode must refuse the bill, got %v", err)
	}
	if len(budget.reqs) != 1 || budget.reqs[0].AccountID != "pur" || budget.reqs[0].DocumentID != "bill-3" || budget.reqs[0].Amount != 100 {
		t.Fatalf("budget request = %+v", budget.reqs)
	}
}

// A bill is checked against the budget of the day it is journaled on, the
// company's calendar day: 22:30 UTC on September 30 is October 1 in Riyadh.
func TestProcessInvoiceAccounting_BudgetCheckIsDatedTheAccountingDay(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD", "timezone": "Asia/Riyadh"})
	mock.Seed("Invoice", map[string]any{"id": "bill-6", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-6",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "total": 100.0, "invoice_date": "2026-09-30T22:30:00Z"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"accounts_payable": "ap", "general_expense": "pur"}}
	svc, ctx := newHookTestService(t, mock, finance)
	budget := &fakeBudgeting{}
	svc.budgeting = budget
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-6"}); err != nil {
		t.Fatal(err)
	}
	journalDay := finance.createdJournal.JournalDate.Format(time.DateOnly)
	if len(budget.reqs) != 1 || budget.reqs[0].Date.Format(time.DateOnly) != "2026-10-01" || journalDay != "2026-10-01" {
		t.Fatalf("budget checked for %+v, journal dated %s; want both 2026-10-01", budget.reqs, journalDay)
	}
}

func TestApproveExpense_SurfacesBudgetWarnings(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Expense", map[string]any{"id": "exp-1", "tenant_id": "t1", "company_id": "c1", "amount": 20.0, "status": "pending", "expense_date": "2026-09-01"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"general_expense": "acc-exp", "employee_payable": "acc-acc"}}
	svc, ctx := newHookTestService(t, mock, finance)
	budget := &fakeBudgeting{res: plugincaps.BudgetCheckResult{OverBudget: true, Warnings: []string{"over"}}}
	svc.budgeting = budget
	out, err := svc.ApproveExpense(ctx, types.ApproveExpenseRequest{ExpenseID: "exp-1"})
	if err != nil {
		t.Fatal(err)
	}
	if w, _ := out["budget_warnings"].([]string); len(w) != 1 {
		t.Fatalf("warnings = %+v", out)
	}
	if r := budget.reqs[0]; r.AccountID != "acc-exp" || r.Amount != 20 || r.DocumentType != plugincaps.BudgetDocExpense {
		t.Fatalf("budget request = %+v", r)
	}

	budget.err = errors.New("budget check: db down")
	mock.Seed("Expense", map[string]any{"id": "exp-2", "tenant_id": "t1", "company_id": "c1", "amount": 20.0, "status": "pending"})
	if _, err := svc.ApproveExpense(ctx, types.ApproveExpenseRequest{ExpenseID: "exp-2"}); err == nil {
		t.Fatal("a block-mode refusal must fail the approval")
	}
}

// With the Budgeting app off for the company there is no budget to check:
// approving an expense and posting a bill go ahead without warnings.
func TestBudgetingOffDoesNotBlockExpensesOrBills(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Expense", map[string]any{"id": "exp-off", "tenant_id": "t1", "company_id": "c1", "amount": 20.0, "status": "pending", "expense_date": "2026-09-01"})
	mock.Seed("Invoice", map[string]any{"id": "bill-off", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-OFF",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "total": 100.0, "invoice_date": "2026-09-01"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{
		"general_expense": "acc-exp", "employee_payable": "acc-acc", "accounts_payable": "ap",
	}}
	svc, ctx := newHookTestService(t, mock, finance)
	svc.budgeting = &fakeBudgeting{err: fmt.Errorf("budgeting.check: %w", plugincaps.ErrCapabilityUnavailable)}
	out, err := svc.ApproveExpense(ctx, types.ApproveExpenseRequest{ExpenseID: "exp-off"})
	if err != nil {
		t.Fatalf("approve with budgeting off: %v", err)
	}
	if w, _ := out["budget_warnings"].([]string); len(w) != 0 {
		t.Fatalf("warnings = %+v, want none", w)
	}
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-off"}); err != nil {
		t.Fatalf("post bill with budgeting off: %v", err)
	}
}

// A rent claim is booked to Rent Expense, so its budget is checked there,
// not against the general expense account.
func TestApproveExpense_ChecksTheBudgetOfItsCategoryAccount(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Account", map[string]any{"id": "acc-rent", "tenant_id": "t1", "company_id": "c1", "account_code": "6100", "account_subtype": "rent_expense", "account_type": "expense", "is_active": true})
	mock.Seed("Expense", map[string]any{"id": "exp-rent", "tenant_id": "t1", "company_id": "c1", "amount": 50.0, "status": "pending", "category": "rent", "expense_date": "2026-09-01"})
	finance := &stubFinanceRepo{accountsByType: map[string]string{"general_expense": "acc-exp", "employee_payable": "acc-acc"}}
	svc, ctx := newHookTestService(t, mock, finance)
	budget := &fakeBudgeting{}
	svc.budgeting = budget
	if _, err := svc.ApproveExpense(ctx, types.ApproveExpenseRequest{ExpenseID: "exp-rent"}); err != nil {
		t.Fatal(err)
	}
	if len(budget.reqs) != 1 || budget.reqs[0].AccountID != "acc-rent" {
		t.Fatalf("budget requests = %+v, want one against acc-rent", budget.reqs)
	}
}

func TestPostingIntoClosedPeriod_OnlyFinanceAdmins(t *testing.T) {
	newSvc := func(status string) (*DefaultService, context.Context, *stubFinanceRepo) {
		mock := testutil.NewMockEntityRepository()
		mock.Seed("FiscalPeriod", map[string]any{"id": "sep", "tenant_id": "t1", "company_id": "c1", "name": "Sep",
			"start_date": "2026-09-01", "end_date": "2026-09-30", "status": status})
		mock.Seed("Invoice", map[string]any{"id": "inv-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "INV-1",
			"invoice_type": "sales", "status": "sent", "total": 100.0, "invoice_date": "2026-09-15"})
		finance := &stubFinanceRepo{accountsByType: map[string]string{"accounts_receivable": "ar", "sales_revenue": "rev"}}
		svc, ctx := newHookTestService(t, mock, finance)
		return svc, ctx, finance
	}
	req := types.ProcessInvoiceAccountingRequest{InvoiceID: "inv-1"}

	svc, ctx, _ := newSvc("closed")
	if _, err := svc.ProcessInvoiceAccounting(ctx, req); err == nil || !strings.Contains(err.Error(), "finance administrator") {
		t.Fatalf("closed period without fiscalperiod:admin must be refused, got %v", err)
	}
	svc, ctx, finance := newSvc("closed")
	svc.authz = allowAllAuthz{}
	if _, err := svc.ProcessInvoiceAccounting(ctx, req); err != nil || finance.createdJournal == nil {
		t.Fatalf("a finance admin may post into a soft-closed period: %v", err)
	}
	svc, ctx, _ = newSvc("locked")
	svc.authz = allowAllAuthz{}
	if _, err := svc.ProcessInvoiceAccounting(ctx, req); err == nil || !strings.Contains(err.Error(), "locked") {
		t.Fatalf("a locked period refuses everyone, got %v", err)
	}
}

func TestNormalizeExchangeRateWrite(t *testing.T) {
	ok := map[string]any{"from_currency": " usd", "to_currency": "egp ", "rate": "48.25", "effective_date": "2026-09-01T00:00:00Z"}
	if err := normalizeExchangeRateWrite(ok, false); err != nil {
		t.Fatal(err)
	}
	if ok["from_currency"] != "USD" || ok["to_currency"] != "EGP" || ok["rate"] != 48.25 || ok["effective_date"] != "2026-09-01" {
		t.Fatalf("normalized = %+v", ok)
	}
	bad := []map[string]any{
		{"from_currency": "USD", "to_currency": "USD", "rate": 1.0, "effective_date": "2026-09-01"},
		{"from_currency": "US", "to_currency": "EGP", "rate": 1.0, "effective_date": "2026-09-01"},
		{"from_currency": "USD", "to_currency": "EGP", "rate": 0.0, "effective_date": "2026-09-01"},
		{"from_currency": "USD", "to_currency": "EGP", "rate": 1.0, "effective_date": "soon"},
		{"from_currency": "USD", "to_currency": "EGP", "rate": 1.0},
	}
	for _, b := range bad {
		if err := normalizeExchangeRateWrite(b, false); err == nil {
			t.Fatalf("accepted %+v", b)
		}
	}
	if err := normalizeExchangeRateWrite(map[string]any{"notes": "x"}, true); err != nil {
		t.Fatalf("partial update of other fields: %v", err)
	}
}

// Two bills for one unit each of a receipt accrued at 100.01 for two units
// clear 100.01 between them, not 50.01 twice.
func TestMatchBillToReceiptPartialBillsClearTheAccrualExactly(t *testing.T) {
	acc := receiptAccrual{Total: 100.01, Decimals: 2, Lines: []receiptAccrualLine{{Key: "p1|", Qty: 2, Value: 100.01}}}
	one := []billLine{{Key: "p1|", Qty: 1, Value: 50}}
	first, _, _ := matchBillToReceipt(one, acc, nil)
	second, _, _ := matchBillToReceipt(one, acc, one)
	if got := math.Round((first+second)*100) / 100; got != 100.01 {
		t.Fatalf("the two bills clear %v + %v = %v, want the accrual 100.01", first, second, got)
	}
}

type stocklessCatalog struct {
	plugincaps.CatalogLookupPort
	products map[string]map[string]any
}

func (c stocklessCatalog) GetProductRecord(_ context.Context, id string) (map[string]any, error) {
	if p, ok := c.products[id]; ok {
		return p, nil
	}
	return nil, apperr.NotFound("product", id)
}

// Freight allocated into stock as a landed cost was credited to the
// landed-cost account: the bill line that charges it clears that account,
// on the receipt's bill or the carrier's own, instead of being expensed again.
func TestProcessInvoiceAccounting_LandedCostLinesClearTheClearingAccount(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	seedAccruedPO(mock)
	mock.Seed("Invoice", map[string]any{"id": "bill-1", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-1",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "goods_receipt_id": "gr-1",
		"total": 1030.0, "tax": 0.0, "invoice_date": "2026-09-01",
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 10.0, "unit_price": 100.0, "subtotal": 1000.0},
			map[string]any{"description": "Freight", "quantity": 1.0, "unit_price": 20.0, "landed_cost": true},
			map[string]any{"description": "Pallets", "quantity": 1.0, "unit_price": 10.0},
		}})
	mock.Seed("Invoice", map[string]any{"id": "bill-carrier", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-C",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s2", "total": 500.0, "tax": 0.0, "invoice_date": "2026-09-01",
		"items": []any{map[string]any{"description": "Sea freight GR-1", "quantity": 1.0, "unit_price": 500.0, "landed_cost": true}}})
	finance := accruedPOFinance()
	finance.accountsByType["landed_cost_clearing"] = "lcc"
	svc, ctx := newHookTestService(t, mock, finance)
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-1"}); err != nil {
		t.Fatal(err)
	}
	assertLedger(t, finance.createdEntries, map[string]float64{"grni": 1000, "lcc": 20, "pur": 10, "ap": -1030})

	finance.createdEntries = nil
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-carrier"}); err != nil {
		t.Fatal(err)
	}
	assertLedger(t, finance.createdEntries, map[string]float64{"lcc": 500, "ap": -500})
}

// A product that keeps no stock (a service) is never received: its bill line
// is an expense, not goods waiting on a receipt.
func TestProcessInvoiceAccounting_ServiceProductsAreBilledAsExpenses(t *testing.T) {
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Invoice", map[string]any{"id": "bill-svc", "tenant_id": "t1", "company_id": "c1", "invoice_number": "BILL-SVC",
		"invoice_type": "purchase", "status": "sent", "supplier_id": "s1", "total": 100.0, "tax": 0.0, "invoice_date": "2026-09-01",
		"items": []any{map[string]any{"product_id": "svc-1", "quantity": 1.0, "unit_price": 100.0}}})
	finance := accruedPOFinance()
	svc, ctx := newHookTestService(t, mock, finance)
	svc.catalog = stocklessCatalog{products: map[string]map[string]any{"svc-1": {"id": "svc-1", "track_inventory": false}}}
	if _, err := svc.ProcessInvoiceAccounting(ctx, types.ProcessInvoiceAccountingRequest{InvoiceID: "bill-svc"}); err != nil {
		t.Fatal(err)
	}
	assertLedger(t, finance.createdEntries, map[string]float64{"pur": 100, "ap": -100})
}
