//go:build integration

package repository

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A posting retried after its transaction rolled back (a serializable retry
// runs the same journal again) takes its number again: the rolled-back
// attempt released it, and reusing it would hand the company's next journal
// the same number.
func TestJournalRetriedAfterARollbackTakesANewNumber(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tn, co := uuid.NewString(), "co-"+uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Numbering Tenant')`, tn); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM journals WHERE tenant_id = $1::uuid`, tn)
		_, _ = pool.Exec(bg, `DELETE FROM document_sequences WHERE tenant_id = $1::uuid`, tn)
		_, _ = pool.Exec(bg, `DELETE FROM companies WHERE tenant_id = $1::uuid`, tn)
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1::uuid`, tn)
	})
	if _, err := pool.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Numbering Co', 'EGP')`, co, tn); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(pool)
	day := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	journal := func() *types.Journal {
		return &types.Journal{
			BaseModel:   types.BaseModel{ID: uuid.NewString(), TenantID: tn, CompanyID: co, CreatedAt: day, UpdatedAt: day},
			JournalType: "general", Status: "draft", JournalDate: &day,
		}
	}

	retried := journal()
	attempt, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateJournalWithEntries(db.ContextWithTx(ctx, attempt), retried, nil); err != nil {
		t.Fatal(err)
	}
	if retried.JournalNumber == "" {
		t.Fatal("the first attempt took no number")
	}
	if err := attempt.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	if err := repo.CreateJournalWithEntries(ctx, retried, nil); err != nil {
		t.Fatal(err)
	}
	next := journal()
	if err := repo.CreateJournalWithEntries(ctx, next, nil); err != nil {
		t.Fatal(err)
	}
	if retried.JournalNumber == next.JournalNumber {
		t.Fatalf("the retried journal and the next one share number %s", next.JournalNumber)
	}
}

// A receipt in the base currency partly applied to a foreign invoice still
// has its unapplied part found (the allocation is in the invoice's currency,
// measured in base); a foreign receipt applied whole is not listed.
func TestUnappliedReceiptsAcrossCurrencies(t *testing.T) {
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
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Credits Tenant')`, tn)
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Credits Co', 'EGP')`, co, tn)
	exec(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2::uuid, $3, 'Customer')`, cust, tn, co)
	invoice := func(name, currency string, rate, total, paid float64) {
		t.Helper()
		exec(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, invoice_type, invoice_number, status,
				currency, exchange_rate, total, amount_paid, balance_due, invoice_date)
			VALUES ($1, $2::uuid, $3, $4, 'sales', $1, 'partially_paid', $5, $6, $7, $8, $9, '2026-09-01T00:00:00Z')`,
			id(name), tn, co, cust, currency, rate, total, paid, total-paid)
	}
	receipt := func(name, currency string, rate, amount float64) {
		t.Helper()
		exec(`INSERT INTO payments (id, tenant_id, company_id, customer_id, payment_type, direction, status,
				currency, exchange_rate, amount, paid_at, payment_number)
			VALUES ($1, $2::uuid, $3, $4, 'receipt', 'in', 'completed', $5, $6, $7, '2026-09-02T00:00:00Z', $1)`,
			id(name), tn, co, cust, currency, rate, amount)
	}
	allocate := func(inv, pay string, amount float64) {
		t.Helper()
		exec(`INSERT INTO invoice_allocations (tenant_id, company_id, invoice_id, source_type, source_id, amount, allocated_on)
			VALUES ($1::uuid, $2, $3, 'payment', $4, $5, '2026-09-02')`, tn, co, id(inv), id(pay), amount)
	}
	// 100 EGP, 1000 JPY of it (50 EGP at 0.05) applied: 50 EGP left.
	invoice("inv-jpy", "JPY", 0.05, 5000, 1000)
	receipt("pay-egp", "EGP", 1, 100)
	allocate("inv-jpy", "pay-egp", 1000)
	// 100 USD applied whole to a USD invoice: nothing left.
	invoice("inv-usd", "USD", 50, 300, 100)
	receipt("pay-usd-whole", "USD", 52, 100)
	allocate("inv-usd", "pay-usd-whole", 100)
	// 100 USD, 40 of it applied: 60 USD left.
	receipt("pay-usd-part", "USD", 52, 100)
	allocate("inv-usd", "pay-usd-part", 40)

	ids, err := NewRepository(pool).UnappliedReceiptIDs(ctx, tn, co, cust)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(ids)
	want := []string{id("pay-egp"), id("pay-usd-part")}
	slices.Sort(want)
	if !slices.Equal(ids, want) {
		t.Fatalf("unapplied receipts = %v, want %v", ids, want)
	}
}
