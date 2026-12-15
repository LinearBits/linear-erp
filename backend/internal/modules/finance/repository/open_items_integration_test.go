//go:build integration

package repository

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A payment's open part is what its allocations left of it, in its own
// currency: an allocation to an invoice in another currency (a base-currency
// payment settling a foreign invoice) spends that invoice's base value, not
// its document amount. The open items add up to the party balance.
func TestOpenItemsPaymentAllocatedAcrossCurrencies(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	ctx = db.ContextWithTx(ctx, tx)

	tn, co, cust := uuid.NewString(), "co-"+uuid.NewString(), "cust-"+uuid.NewString()
	id := func(name string) string { return name + "-" + co }
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Open Items Tenant')`, tn)
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Open Items Co', 'EGP')`, co, tn)
	exec(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2::uuid, $3, 'Customer')`, cust, tn, co)
	invoice := func(name, status string, total, due float64) {
		t.Helper()
		exec(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, invoice_type, invoice_number, status,
				currency, exchange_rate, total, amount_paid, balance_due, invoice_date)
			VALUES ($1, $2::uuid, $3, $4, 'sales', $1, $5, 'USD', 48, $6, $7, $8, '2026-09-01')`,
			id(name), tn, co, cust, status, total, total-due, due)
	}
	payment := func(name, currency string, rate, amount float64) {
		t.Helper()
		exec(`INSERT INTO payments (id, tenant_id, company_id, customer_id, payment_type, direction, status,
				currency, exchange_rate, amount, paid_at)
			VALUES ($1, $2::uuid, $3, $4, 'receipt', 'in', 'completed', $5, $6, $7, '2026-09-10')`,
			id(name), tn, co, cust, currency, rate, amount)
	}
	allocate := func(inv, pay string, amount float64) {
		t.Helper()
		exec(`INSERT INTO invoice_allocations (tenant_id, company_id, invoice_id, source_type, source_id, amount, allocated_on)
			VALUES ($1::uuid, $2, $3, 'payment', $4, $5, '2026-09-10')`, tn, co, id(inv), id(pay), amount)
	}
	// 100 USD at 48 (4800 EGP) settled in full by a 5000 EGP payment: 200 EGP
	// of the payment stay unapplied.
	invoice("inv-settled", "paid", 100, 0)
	payment("pay-egp", "EGP", 1, 5000)
	allocate("inv-settled", "pay-egp", 100)
	// 100 USD at 48, 60 of it settled by a 100 USD payment booked at 50.
	invoice("inv-part", "partially_paid", 100, 40)
	payment("pay-usd", "USD", 50, 100)
	allocate("inv-part", "pay-usd", 60)

	repo := NewRepository(pool)
	items, err := repo.OpenItems(ctx, tn, co, types.SideReceivable, time.Date(2026, 9, 30, 23, 59, 59, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	type open struct{ base, foreign float64 }
	got := map[string]open{}
	var total float64
	for _, it := range items {
		got[it.ID] = open{it.Amount, it.ForeignAmount}
		total += it.Amount
	}
	want := map[string]open{
		id("pay-egp"):  {-200, -200},
		id("inv-part"): {1920, 40},
		id("pay-usd"):  {-2000, -40},
	}
	if len(got) != len(want) {
		t.Fatalf("open items = %+v, want %+v", got, want)
	}
	for k, w := range want {
		if g := got[k]; math.Abs(g.base-w.base) > 1e-6 || math.Abs(g.foreign-w.foreign) > 1e-6 {
			t.Fatalf("open item %s = %+v, want %+v (all: %+v)", k, g, w, got)
		}
	}
	balance, err := repo.ReceivableBalance(ctx, tn, co, cust)
	if err != nil || math.Abs(balance-total) > 1e-6 {
		t.Fatalf("party balance = %v, %v; open items total %v", balance, err, total)
	}
}

// A document date picked as a calendar day is stored as that day's UTC
// midnight. West of UTC that instant is still the evening before, so a
// document dated tomorrow must not be open as of today, while one stamped with
// a time is placed by the company's clock.
func TestOpenItemsDateOnlyDocumentsWestOfUTC(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	ctx = db.ContextWithTx(ctx, tx)

	tn, co, cust := uuid.NewString(), "co-"+uuid.NewString(), "cust-"+uuid.NewString()
	id := func(name string) string { return name + "-" + co }
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Open Items Tenant West')`, tn)
	exec(`INSERT INTO companies (id, tenant_id, name, currency, timezone) VALUES ($1, $2::uuid, 'Open Items NY', 'USD', 'America/New_York')`, co, tn)
	exec(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2::uuid, $3, 'Customer')`, cust, tn, co)
	invoice := func(name, at string) {
		t.Helper()
		exec(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, invoice_type, invoice_number, status,
				currency, total, amount_paid, balance_due, invoice_date)
			VALUES ($1, $2::uuid, $3, $4, 'sales', $1, 'sent', 'USD', 100, 0, 100, $5::timestamptz)`,
			id(name), tn, co, cust, at)
	}
	invoice("inv-tomorrow", "2026-09-02T00:00:00Z") // dated 2 September
	invoice("inv-tonight", "2026-09-02T03:00:00Z")  // stamped 23:00 on 1 September in New York
	exec(`INSERT INTO payments (id, tenant_id, company_id, customer_id, payment_type, direction, status, currency, amount, paid_at)
		VALUES ($1, $2::uuid, $3, $4, 'receipt', 'in', 'completed', 'USD', 30, '2026-09-02T00:00:00Z'::timestamptz)`,
		id("pay-tomorrow"), tn, co, cust)

	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool)
	openOn := func(day int) map[string]bool {
		t.Helper()
		items, err := repo.OpenItems(ctx, tn, co, types.SideReceivable, time.Date(2026, 9, day, 23, 59, 59, 0, newYork))
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, it := range items {
			got[it.ID] = true
		}
		return got
	}
	if got := openOn(1); len(got) != 1 || !got[id("inv-tonight")] {
		t.Fatalf("open as of 1 September = %v, want only the invoice stamped that evening", got)
	}
	if got := openOn(2); len(got) != 3 {
		t.Fatalf("open as of 2 September = %v, want both invoices and the payment", got)
	}
}
