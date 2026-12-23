//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type documentsFixture struct {
	ctx       context.Context
	t         *testing.T
	tn, co    string
	customer  string
	supplier  string
	register  string
	execRaw   func(q string, args ...any)
	documents *DocumentsPort
}

func newDocumentsFixture(t *testing.T) *documentsFixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	ctx = db.ContextWithTx(ctx, tx)
	f := &documentsFixture{
		ctx: ctx, t: t, tn: uuid.NewString(), co: "co-" + uuid.NewString(),
		documents: NewDocumentsPort(pool),
	}
	f.customer, f.supplier, f.register = "cust-"+f.co, "sup-"+f.co, "reg-"+f.co
	f.execRaw = func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	f.execRaw(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Documents Tenant')`, f.tn)
	f.execRaw(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Documents Co', 'USD')`, f.co, f.tn)
	f.execRaw(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2::uuid, $3, 'Customer')`, f.customer, f.tn, f.co)
	f.execRaw(`INSERT INTO vendors (id, tenant_id, company_id, name) VALUES ($1, $2::uuid, $3, 'Supplier')`, f.supplier, f.tn, f.co)
	f.execRaw(`INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2::uuid, $3, 'Till')`, f.register, f.tn, f.co)
	return f
}

func (f *documentsFixture) sale(id string) {
	f.t.Helper()
	f.execRaw(`INSERT INTO sales (id, tenant_id, company_id, register_id, currency, status, total)
		VALUES ($1, $2::uuid, $3, $4, 'USD', 'completed', 10)`, id, f.tn, f.co, f.register)
}

// payment records a payment; deleted marks it deleted.
func (f *documentsFixture) payment(paymentType, referenceType, referenceID, method, status, direction string, amount float64, payload string, deleted bool) {
	f.t.Helper()
	var deletedAt any
	if deleted {
		deletedAt = time.Now()
	}
	var paidAt any
	if status == "completed" {
		paidAt = time.Now()
	}
	f.execRaw(`INSERT INTO payments (id, tenant_id, company_id, currency, payment_type, reference_type, reference_id,
			payment_method, status, direction, amount, raw_payload, paid_at, deleted_at)
		VALUES ($1, $2::uuid, $3, 'USD', $4, NULLIF($5, ''), NULLIF($6, ''), $7, $8, $9, $10, $11::jsonb, $12, $13)`,
		uuid.NewString(), f.tn, f.co, paymentType, referenceType, referenceID, method, status, direction, amount, payload, paidAt, deletedAt)
}

// Tenders are summed per method over the payments of the sales and returns
// the sales module counted: a split payment under each method, a refund under
// its own, a sale outside the window not at all.
func TestDocumentsPortTenderRevenue(t *testing.T) {
	f := newDocumentsFixture(t)
	saleA, saleVoid, saleC, returnA := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, id := range []string{saleA, saleVoid, saleC} {
		f.sale(id)
	}
	f.payment("sale_payment", "sale", saleA, "cash", "completed", "in", 60, `{}`, false)
	f.payment("sale_payment", "sale", saleA, " Card ", "completed", "in", 55, `{}`, false)
	f.payment("sale_payment", "sale", saleVoid, "cash", "completed", "in", 50, `{}`, false)
	f.payment("sale_payment", "sale", saleC, "card", "completed", "in", 20, `{}`, false)
	f.payment("sale_payment", "sale", saleC, "card", "completed", "in", 999, `{}`, true)
	f.payment("return_refund", "return", returnA, "cash", "completed", "out", 57.5, `{"return_id":"`+returnA+`"}`, false)

	got, err := f.documents.TenderRevenue(f.ctx, f.tn, f.co, []string{saleA, saleC}, []string{returnA})
	if err != nil {
		t.Fatal(err)
	}
	want := []plugincaps.TenderRevenue{
		{Method: "card", Taken: 75, Net: 75},
		{Method: "cash", Taken: 60, Refunded: 57.5, Net: 2.5},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("tenders = %+v, want %+v", got, want)
	}
	if none, err := f.documents.TenderRevenue(f.ctx, f.tn, f.co, nil, nil); err != nil || none == nil || len(none) != 0 {
		t.Fatalf("no documents = %+v, %v", none, err)
	}
	if other, err := f.documents.TenderRevenue(f.ctx, uuid.NewString(), f.co, []string{saleA}, nil); err != nil || len(other) != 0 {
		t.Fatalf("another tenant = %+v, %v", other, err)
	}
}

// What finance recorded per sale, exact: the sale_payment rows not deleted
// (any status), and the completed inbound ones per method and in cash.
func TestDocumentsPortSalePaymentSummaries(t *testing.T) {
	f := newDocumentsFixture(t)
	backed, split, pending, deleted, none := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, id := range []string{backed, split, pending, deleted, none} {
		f.sale(id)
	}
	f.payment("sale_payment", "sale", backed, " Cash ", "completed", "in", 8.1, `{}`, false)
	f.payment("sale_payment", "sale", backed, "cash", "completed", "in", 0.2, `{}`, false)
	f.payment("sale_payment", "sale", split, "card", "completed", "in", 5, `{}`, false)
	f.payment("sale_payment", "sale", split, "cash-payment", "completed", "in", 4, `{}`, false)
	f.payment("sale_payment", "sale", pending, "cash", "pending", "in", 7, `{}`, false)
	f.payment("sale_payment", "sale", deleted, "cash", "completed", "in", 4, `{}`, true)

	got, err := f.documents.SalePaymentSummaries(f.ctx, f.tn, f.co, []string{backed, split, pending, deleted, none})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("summaries = %+v, want backed, split, pending and the deleted one's empty summary", got)
	}
	if s := got[backed]; s.Recorded != 2 || s.CashIn.String() != "8.3" || s.TendersIn[" Cash "].String() != "8.1" || s.TendersIn["cash"].String() != "0.2" {
		t.Fatalf("payment-backed = %+v", s)
	}
	if s := got[split]; s.Recorded != 2 || s.CashIn.String() != "4" || s.TendersIn["card"].String() != "5" || len(s.TendersIn) != 2 {
		t.Fatalf("split = %+v", s)
	}
	if s := got[pending]; s.Recorded != 1 || !s.CashIn.IsZero() || len(s.TendersIn) != 0 {
		t.Fatalf("pending = %+v, want recorded but nothing taken", s)
	}
	if s := got[deleted]; s.Recorded != 0 || len(s.TendersIn) != 0 {
		t.Fatalf("deleted = %+v, want nothing recorded", s)
	}
	if _, ok := got[none]; ok {
		t.Fatalf("a sale without payments has a summary: %+v", got[none])
	}
}

// A session's money besides its sales, net per method: completed deposits,
// refunds of them, settlements and money put on credit that name the session;
// not its sales, another session's, a voided one or an earlier shift's.
func TestDocumentsPortSessionPayments(t *testing.T) {
	f := newDocumentsFixture(t)
	mine, opened := uuid.NewString(), time.Now().Add(-time.Hour)
	here := `{"session_id": "` + mine + `"}`
	f.payment("customer_deposit", "sales_order", uuid.NewString(), "card", "completed", "in", 60.1, here, false)
	f.payment("deposit_refund", "sales_order", uuid.NewString(), "card", "completed", "out", 20, here, false)
	f.payment("customer_settlement", "customer", f.customer, "card", "completed", "in", 15.2, here, false)
	f.payment("store_credit_deposit", "customer", f.customer, "bank_transfer", "completed", "in", 7, here, false)
	f.payment("visit_deposit_return", "reservation", uuid.NewString(), "mobile", "completed", "out", 3, here, false)
	f.payment("customer_deposit", "sales_order", uuid.NewString(), "card", "voided", "in", 100, here, false)
	f.payment("customer_deposit", "sales_order", uuid.NewString(), "card", "completed", "in", 100, here, true)
	f.payment("customer_deposit", "sales_order", uuid.NewString(), "card", "completed", "in", 100, `{"session_id": "another"}`, false)
	f.payment("customer_deposit", "sales_order", uuid.NewString(), "card", "completed", "in", 100, `{}`, false)
	sale := uuid.NewString()
	f.sale(sale)
	f.payment("sale_payment", "sale", sale, "card", "completed", "in", 100, here, false)

	got, err := f.documents.SessionPayments(f.ctx, f.tn, f.co, mine, opened)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got["card"].String() != "55.3" || got["bank_transfer"].String() != "7" || got["mobile"].String() != "-3" {
		t.Fatalf("session payments = %v, want card 55.3, bank_transfer 7, mobile -3", got)
	}
	for name, ask := range map[string]struct {
		tenant, session string
		opened          time.Time
	}{
		"no session":     {f.tn, "", opened},
		"a later shift":  {f.tn, mine, time.Now().Add(time.Hour)},
		"another tenant": {uuid.NewString(), mine, opened},
	} {
		if got, err := f.documents.SessionPayments(f.ctx, ask.tenant, f.co, ask.session, ask.opened); err != nil || len(got) != 0 {
			t.Fatalf("%s = %v, %v, want nothing", name, got, err)
		}
	}
}

// The shop tiles' invoices: open sales invoices in base currency and the
// latest invoices raised outside the POS, not drafts or bills.
func TestDocumentsPortSalesInvoices(t *testing.T) {
	f := newDocumentsFixture(t)
	now := time.Now().UTC()
	posSale := uuid.NewString()
	f.sale(posSale)
	invoice := `INSERT INTO invoices (id, tenant_id, company_id, currency, invoice_type, status, total, amount_paid, balance_due, due_at, invoice_date, invoice_number, customer_name, sale_id, customer_id, supplier_id)
		VALUES ($1, $2::uuid, $3, 'USD', $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`
	past, future := now.Add(-48*time.Hour), now.Add(48*time.Hour)
	f.execRaw(invoice, uuid.NewString(), f.tn, f.co, "sales", "sent", 100, 0, 100, future, now.Add(-10*time.Minute), "INV-1", "Omar", nil, f.customer, nil)
	f.execRaw(invoice, uuid.NewString(), f.tn, f.co, "sales", "partially_paid", 80, 30, 50, past, now.Add(-20*time.Minute), "INV-2", "Hana", nil, f.customer, nil)
	f.execRaw(invoice, uuid.NewString(), f.tn, f.co, "sales", "draft", 70, 0, 70, nil, now.Add(-30*time.Minute), "", "Draft", nil, f.customer, nil)
	f.execRaw(invoice, uuid.NewString(), f.tn, f.co, "sales", "paid", 40, 40, 0, nil, now.Add(-2*time.Minute), "POS-1", "", posSale, nil, nil)
	f.execRaw(invoice, uuid.NewString(), f.tn, f.co, "purchase", "sent", 300, 0, 300, nil, now, "BILL-1", "", nil, nil, f.supplier)
	// A foreign invoice owes its balance at the rate it was posted with.
	f.execRaw(`INSERT INTO invoices (id, tenant_id, company_id, currency, exchange_rate, invoice_type, status, total, amount_paid, balance_due, invoice_date, invoice_number, customer_id)
		VALUES ($1, $2::uuid, $3, 'EUR', 50, 'sales', 'sent', 10, 0, 10, $4, 'INV-FX', $5)`, uuid.NewString(), f.tn, f.co, now.Add(-40*time.Minute), f.customer)

	open, err := f.documents.OpenSalesInvoices(f.ctx, f.tn, f.co, nil)
	if err != nil || open != (plugincaps.OpenInvoiceSummary{Count: 3, Amount: 650, Overdue: 1}) {
		t.Fatalf("open invoices = %+v, %v; want 100 + 50 + 10 EUR at 50 = 650 over 3", open, err)
	}
	if none, err := f.documents.OpenSalesInvoices(f.ctx, f.tn, f.co, plugincaps.RowScope{"id": "no-rows"}); err != nil || none.Count != 0 {
		t.Fatalf("scoped to no rows = %+v, %v", none, err)
	}

	recent, err := f.documents.RecentSalesInvoices(f.ctx, f.tn, f.co, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	var numbers []string
	for _, a := range recent {
		numbers = append(numbers, a.Kind+":"+a.Number)
	}
	want := []string{"invoice:INV-1", "invoice:INV-2", "invoice:INV-FX"}
	if len(numbers) != len(want) || numbers[0] != want[0] || numbers[1] != want[1] || numbers[2] != want[2] {
		t.Fatalf("recent invoices = %v, want %v", numbers, want)
	}
	// The list is shown in the company currency: 10 EUR at 50.
	if fx := recent[2]; fx.Total != 500 {
		t.Fatalf("foreign invoice = %+v, want a total of 500", fx)
	}
	if limited, err := f.documents.RecentSalesInvoices(f.ctx, f.tn, f.co, nil, 1); err != nil || len(limited) != 1 || limited[0].Number != "INV-1" {
		t.Fatalf("limit 1 = %+v, %v", limited, err)
	}
}

// A goods receipt's draft bill is found by its id and receipt in the company.
func TestDocumentsPortReceiptBillID(t *testing.T) {
	f := newDocumentsFixture(t)
	receipt := "gr-" + f.co
	f.execRaw(`INSERT INTO goods_receipts (id, tenant_id, company_id, supplier_id) VALUES ($1, $2::uuid, $3, $4)`, receipt, f.tn, f.co, f.supplier)
	bill := "bill-" + receipt
	f.execRaw(`INSERT INTO invoices (id, tenant_id, company_id, currency, invoice_type, status, total, amount_paid, balance_due, supplier_id, goods_receipt_id)
		VALUES ($1, $2::uuid, $3, 'USD', 'purchase', 'draft', 10, 0, 10, $4, $5)`, bill, f.tn, f.co, f.supplier, receipt)
	if got, err := f.documents.ReceiptBillID(f.ctx, f.tn, f.co, bill, receipt); err != nil || got != bill {
		t.Fatalf("bill = %q, %v", got, err)
	}
	if got, err := f.documents.ReceiptBillID(f.ctx, f.tn, f.co, bill, "gr-other"); err != nil || got != "" {
		t.Fatalf("another receipt's bill = %q, %v", got, err)
	}
	f.execRaw(`UPDATE invoices SET deleted_at = now() WHERE id = $1`, bill)
	if got, err := f.documents.ReceiptBillID(f.ctx, f.tn, f.co, bill, receipt); err != nil || got != "" {
		t.Fatalf("deleted bill = %q, %v", got, err)
	}
}

// A subscription is overdue by calendar days in the company's timezone; a due
// date written as a UTC midnight is its own day even west of UTC.
func TestDocumentsPortSubscriptionInvoices(t *testing.T) {
	f := newDocumentsFixture(t)
	sub := "sub-" + f.co
	f.execRaw(`INSERT INTO customer_subscriptions (id, tenant_id, company_id, status, billing_cycle, amount, currency, customer_id, next_billing_date)
		VALUES ($1, $2::uuid, $3, 'active', 'monthly', 10, 'USD', $4, '2026-11-01')`, sub, f.tn, f.co, f.customer)
	invoice := "inv-" + f.co
	f.execRaw(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, subscription_id, invoice_type, invoice_number, status, total, amount_paid, balance_due, due_at)
		VALUES ($1, $2::uuid, $3, $4, $5, 'sales', $1, 'sent', 10, 0, 10, '2026-09-27T22:00:00Z')`, invoice, f.tn, f.co, f.customer, sub)
	day := func(s string) time.Time {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	overdue := func(cutoff, tz string) bool {
		t.Helper()
		got, err := f.documents.SubscriptionHasOverdueInvoice(f.ctx, f.tn, f.co, sub, day(cutoff), tz)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	// 22:00 UTC on the 27th is the 28th in Cairo.
	if overdue("2026-09-28", "Africa/Cairo") || !overdue("2026-09-29", "Africa/Cairo") {
		t.Fatal("Cairo due day is the 28th")
	}
	// A UTC midnight due date is that day, even in New York.
	f.execRaw(`UPDATE invoices SET due_at = '2026-10-10T00:00:00Z' WHERE id = $1`, invoice)
	if overdue("2026-10-10", "America/New_York") || !overdue("2026-10-11", "America/New_York") {
		t.Fatal("a UTC-midnight due date is its own day west of UTC")
	}

	refs, err := f.documents.SubscriptionsWithOpenInvoicesDueBefore(f.ctx, time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ref := range refs {
		if ref.SubscriptionID == sub {
			found = ref.TenantID == f.tn && ref.CompanyID == f.co
		}
	}
	if !found {
		t.Fatalf("open invoice due before the 11th not listed for %s: %+v", sub, refs)
	}
	refs, err = f.documents.SubscriptionsWithOpenInvoicesDueBefore(f.ctx, time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range refs {
		if ref.SubscriptionID == sub {
			t.Fatalf("an invoice due at the instant is listed: %+v", ref)
		}
	}
	f.execRaw(`UPDATE invoices SET status = 'paid', amount_paid = 10, balance_due = 0 WHERE id = $1`, invoice)
	if overdue("2026-12-01", "UTC") {
		t.Fatal("a paid invoice is not overdue")
	}
}

// What a customer was invoiced outside the tills: issued invoices less their
// credit notes, in base currency, on the company's days.
func TestDocumentsPortInvoicedByCustomer(t *testing.T) {
	f := newDocumentsFixture(t)
	posSale := uuid.NewString()
	f.sale(posSale)
	add := func(kind, status string, total, rate float64, day string, sale, credits any, opening bool) string {
		id := uuid.NewString()
		f.execRaw(`INSERT INTO invoices (id, invoice_number, tenant_id, company_id, currency, exchange_rate, invoice_type, status, total, amount_paid, balance_due, invoice_date, customer_id, sale_id, credited_invoice_id, is_opening, due_at)
			VALUES ($1, 'N-' || $1, $2::uuid, $3, CASE WHEN $6 = 1 THEN 'USD' ELSE 'EUR' END, $6, $4, $5, $7::numeric, CASE WHEN $5 = 'paid' THEN $7::numeric ELSE 0 END, CASE WHEN $5 = 'paid' THEN 0 ELSE $7::numeric END, $8::timestamptz, $9, $10, $11, $12, $8::timestamptz)`,
			id, f.tn, f.co, kind, status, rate, total, day, f.customer, sale, credits, opening)
		return id
	}
	first := add("sales", "sent", 100, 1, "2026-09-03T00:00:00Z", nil, nil, false)
	// 23:30 UTC on the 20th is already the 21st in Cairo.
	add("sales", "paid", 10, 50, "2026-09-20T23:30:00Z", nil, nil, false)
	add("credit_note", "sent", 30, 1, "2026-09-10T00:00:00Z", nil, first, false)
	add("sales", "draft", 999, 1, "2026-09-05T00:00:00Z", nil, nil, false)
	add("sales", "paid", 999, 1, "2026-09-05T00:00:00Z", posSale, nil, false)
	add("sales", "sent", 999, 1, "2026-08-31T00:00:00Z", nil, nil, false)
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Fatal(err)
	}
	window := plugincaps.SalesWindow{
		TenantID: f.tn, CompanyID: f.co, TZ: "Africa/Cairo",
		Start: time.Date(2026, 9, 1, 0, 0, 0, 0, cairo), End: time.Date(2026, 9, 22, 0, 0, 0, 0, cairo),
	}
	got, err := f.documents.InvoicedByCustomer(f.ctx, window)
	if err != nil {
		t.Fatal(err)
	}
	day := func(d int) time.Time { return time.Date(2026, 9, d, 0, 0, 0, 0, time.UTC) }
	want := plugincaps.CustomerPurchases{CustomerID: f.customer, Orders: 2, Spent: 570, First: day(3), Last: day(21)}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("invoiced = %+v, want %+v", got, want)
	}
	window.End = time.Date(2026, 9, 21, 0, 0, 0, 0, cairo)
	if got, err = f.documents.InvoicedByCustomer(f.ctx, window); err != nil || len(got) != 1 || got[0].Orders != 1 || got[0].Spent != 70 {
		t.Fatalf("to the 20th = %+v, %v; want 1 invoice, 70", got, err)
	}
	window.TenantID = uuid.NewString()
	if got, err = f.documents.InvoicedByCustomer(f.ctx, window); err != nil || len(got) != 0 {
		t.Fatalf("another tenant = %+v, %v", got, err)
	}
}
