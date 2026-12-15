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

// A statement's moves bring the open-items balance at the start of a period
// to the one at its end: invoices and credit notes at what they put on the
// account (a till sale only its part left on account), receipts, and a
// voided receipt both on its day and again, reversed, on the day it was voided.
func TestCustomerStatementLinesAddUpToTheOpenItems(t *testing.T) {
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
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Statement Tenant')`, tn)
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Statement Co', 'EGP')`, co, tn)
	exec(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2::uuid, $3, 'Customer')`, cust, tn, co)
	exec(`INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2::uuid, $3, 'Till')`, id("register"), tn, co)
	doc := func(name, kind, status string, total, due float64, day string, sale bool) {
		t.Helper()
		var saleID any
		if sale {
			saleID = uuid.NewString()
			exec(`INSERT INTO sales (id, tenant_id, company_id, customer_id, register_id, status, total)
				VALUES ($1, $2::uuid, $3, $4, $5, 'completed', $6)`, saleID, tn, co, cust, id("register"), total)
		}
		exec(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, invoice_type, invoice_number, status,
				currency, exchange_rate, total, amount_paid, balance_due, invoice_date, sale_id)
			VALUES ($1, $2::uuid, $3, $4, $5, $1, $6, 'EGP', 1, $7, $8, $9, ($10 || 'T00:00:00Z')::timestamptz, $11)`,
			id(name), tn, co, cust, kind, status, total, total-due, due, day, saleID)
	}
	payment := func(name string, amount float64, day string, voidedAt any) {
		t.Helper()
		status := "completed"
		if voidedAt != nil {
			status = "voided"
		}
		exec(`INSERT INTO payments (id, tenant_id, company_id, customer_id, payment_type, direction, status,
				currency, exchange_rate, amount, paid_at, voided_at, payment_number)
			VALUES ($1, $2::uuid, $3, $4, 'receipt', 'in', $5, 'EGP', 1, $6, ($7 || 'T00:00:00Z')::timestamptz, $8::timestamptz, $1)`,
			id(name), tn, co, cust, status, amount, day, voidedAt)
	}
	allocate := func(inv, source, kind string, amount float64, day string) {
		t.Helper()
		exec(`INSERT INTO invoice_allocations (tenant_id, company_id, invoice_id, source_type, source_id, amount, allocated_on)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7::date)`, tn, co, id(inv), kind, id(source), amount, day)
	}
	doc("inv-before", "sales", "paid", 100, 0, "2026-08-20", false)
	payment("pay-before", 100, "2026-08-25", nil)
	allocate("inv-before", "pay-before", "payment", 100, "2026-08-25")
	doc("inv-1", "sales", "partially_paid", 300, 120, "2026-09-02", false)
	doc("cn-1", "credit_note", "paid", 30, 0, "2026-09-05", false)
	allocate("inv-1", "cn-1", "credit_note", 30, "2026-09-05")
	payment("pay-1", 150, "2026-09-10", nil)
	allocate("inv-1", "pay-1", "payment", 150, "2026-09-10")
	payment("pay-voided", 50, "2026-09-12", "2026-09-14T09:00:00Z")
	doc("till-cash", "sales", "paid", 80, 0, "2026-09-15", true)
	doc("till-account", "sales", "sent", 60, 60, "2026-09-16", true)
	doc("cancelled-issued", "sales", "cancelled", 40, 40, "2026-09-17", false)
	doc("cancelled-draft", "sales", "cancelled", 50, 50, "2026-09-17", false)
	exec(`INSERT INTO journals (id, tenant_id, company_id, status, journal_type, dedupe_key, created_at)
		VALUES ($1, $2::uuid, $3, 'posted', 'reversal', $4, '2026-09-20T09:00:00Z')`, id("reversal"), tn, co,
		"invoice_void:"+id("cancelled-issued"))

	repo := NewRepository(pool)
	from, to := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	moves, err := repo.CustomerStatementLines(ctx, tn, co, cust, from, to, "UTC", nil)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	var sum float64
	for _, m := range moves {
		kinds = append(kinds, m.Kind+":"+m.Day.Format("01-02"))
		sum += m.Amount
	}
	want := []string{"invoice:09-02", "credit_note:09-05", "payment:09-10", "payment:09-12", "payment_void:09-14", "sale:09-16", "invoice:09-17", "invoice_void:09-20"}
	if len(kinds) != len(want) {
		t.Fatalf("moves = %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("moves = %v, want %v", kinds, want)
		}
	}
	openTotal := func(day time.Time) float64 {
		items, err := repo.OpenItems(ctx, tn, co, types.SideReceivable, day.Add(24*time.Hour-time.Second))
		if err != nil {
			t.Fatal(err)
		}
		var total float64
		for _, it := range items {
			if it.PartyID == cust {
				total += it.Amount
			}
		}
		return total
	}
	opening, closing := openTotal(from.AddDate(0, 0, -1)), openTotal(to)
	if preCancellation := openTotal(time.Date(2026, 9, 19, 0, 0, 0, 0, time.UTC)); math.Abs(preCancellation-220) > 1e-6 {
		t.Fatalf("before cancellation = %v, want 220 including the issued invoice", preCancellation)
	}
	if math.Abs(opening+sum-closing) > 1e-6 {
		t.Fatalf("opening %v + moves %v != closing %v", opening, sum, closing)
	}
	if math.Abs(closing-180) > 1e-6 {
		t.Fatalf("closing = %v, want 180 (120 on the invoice, 60 on account)", closing)
	}
}

// A return credit is numbered after its return, which the sales module owns:
// the statement lists the returns credited to the customer, takes their
// numbers in and orders same-moment moves by them as before.
func TestCustomerStatementNumbersReturnCredits(t *testing.T) {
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
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Statement Tenant')`, tn)
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Statement Co', 'EGP')`, co, tn)
	exec(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2::uuid, $3, 'Customer')`, cust, tn, co)
	inv := "inv-" + co
	exec(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, invoice_type, invoice_number, status,
			currency, exchange_rate, total, amount_paid, balance_due, invoice_date)
		VALUES ($1, $2::uuid, $3, $4, 'sales', $1, 'partially_paid', 'EGP', 1, 100, 50, 50, '2026-09-02T00:00:00Z')`, inv, tn, co, cust)
	retA, retB := "ret-a-"+co, "ret-b-"+co
	for _, ret := range []string{retA, retB} {
		exec(`INSERT INTO invoice_allocations (tenant_id, company_id, invoice_id, source_type, source_id, amount, allocated_on)
			VALUES ($1::uuid, $2, $3, 'return', $4, 25, '2026-09-05')`, tn, co, inv, ret)
	}

	repo := NewRepository(pool)
	ids, err := repo.CustomerStatementReturnIDs(ctx, tn, co, cust)
	if err != nil || len(ids) != 2 {
		t.Fatalf("returns credited = %v, %v", ids, err)
	}
	from, to := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	lines := func(numbers map[string]string) []string {
		t.Helper()
		moves, err := repo.CustomerStatementLines(ctx, tn, co, cust, from, to, "UTC", numbers)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, m := range moves {
			if m.Kind == "return" {
				if m.Amount != -25 || m.Day.Format(time.DateOnly) != "2026-09-05" {
					t.Fatalf("return move = %+v", m)
				}
				out = append(out, m.ID+"="+m.Number)
			}
		}
		return out
	}
	// The same moment: the numbers order the moves (R-1 before R-2).
	got := lines(map[string]string{retA: "R-2", retB: "R-1"})
	if want := []string{retB + "=R-1", retA + "=R-2"}; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("numbered returns = %v, want %v", got, want)
	}
	// Without the sales module the moves are listed unnumbered.
	if got := lines(nil); len(got) != 2 || got[0] != retA+"=" || got[1] != retB+"=" {
		t.Fatalf("unnumbered returns = %v", got)
	}
}
