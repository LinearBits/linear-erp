package erpschema_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

// party_open_balance, as the migrations define it, reads the tables of the
// caller's search_path; this test points it at bare copies of them.
func TestPartyOpenBalanceFullyAllocatedFXPayments(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	dsn, name := throwawayDatabase(t, ctx, "lb_party_balance_test")
	pool := openDatabase(t, ctx, dsn, name)
	if err := testutil.MigrateDatabase(t, ctx, pool); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	schema := fmt.Sprintf("fx_balance_%d", time.Now().UnixNano())
	for _, statement := range []string{
		"CREATE SCHEMA " + schema,
		"SET LOCAL search_path = " + schema + ", erp",
		"CREATE TABLE companies (id text, tenant_id uuid, currency text)",
		"CREATE TABLE invoices (id text, tenant_id uuid, company_id text, customer_id text, supplier_id text, invoice_type text, currency text, balance_due numeric, exchange_rate numeric, status text, deleted_at timestamptz)",
		"CREATE TABLE payments (id text, tenant_id uuid, company_id text, customer_id text, supplier_id text, payment_type text, currency text, amount numeric, exchange_rate numeric, status text, deleted_at timestamptz, voided_at timestamptz, voided boolean)",
		"CREATE TABLE invoice_allocations (tenant_id uuid, company_id text, invoice_id text, source_type text, source_id text, amount numeric, voided_at timestamptz)",
		"CREATE TABLE credit_refund_allocations (tenant_id uuid, company_id text, source_type text, source_id text, amount numeric, voided_at timestamptz)",
	} {
		if _, err := tx.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	const tenantID = "00000000-0000-0000-0000-000000000001"
	if _, err := tx.Exec(ctx, "INSERT INTO companies (id, tenant_id, currency) VALUES ('c1', $1::uuid, 'USD')", tenantID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, side, invoiceType, paymentType, invoiceCurrency, paymentCurrency string
		invoiceRate, paymentRate, paymentAmount, allocationAmount              float64
	}{
		{"receivable foreign FX", "receivable", "sales", "receipt", "EUR", "EUR", 2, 2.1, 100, 100},
		{"payable foreign FX", "payable", "purchase", "disbursement", "EUR", "EUR", 2, 2.1, 100, 100},
		{"base payment to foreign invoice", "receivable", "sales", "receipt", "EUR", "USD", 2, 1, 200, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tx.Exec(ctx, "TRUNCATE invoices, payments, invoice_allocations"); err != nil {
				t.Fatal(err)
			}
			customerID, supplierID := any(nil), any(nil)
			if tc.side == "receivable" {
				customerID = "party-1"
			} else {
				supplierID = "party-1"
			}
			if _, err := tx.Exec(ctx, `INSERT INTO invoices
				(id, tenant_id, company_id, customer_id, supplier_id, invoice_type, currency, balance_due, exchange_rate, status)
				VALUES ('inv-1', $1::uuid, 'c1', $2, $3, $4, $5, 0, $6, 'paid')`,
				tenantID, customerID, supplierID, tc.invoiceType, tc.invoiceCurrency, tc.invoiceRate); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO payments
				(id, tenant_id, company_id, customer_id, supplier_id, payment_type, currency, amount, exchange_rate, status, voided)
				VALUES ('pay-1', $1::uuid, 'c1', $2, $3, $4, $5, $6, $7, 'completed', false)`,
				tenantID, customerID, supplierID, tc.paymentType, tc.paymentCurrency, tc.paymentAmount, tc.paymentRate); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO invoice_allocations
				(tenant_id, company_id, invoice_id, source_type, source_id, amount)
				VALUES ($1::uuid, 'c1', 'inv-1', 'payment', 'pay-1', $2)`, tenantID, tc.allocationAmount); err != nil {
				t.Fatal(err)
			}
			var balance float64
			if err := tx.QueryRow(ctx, "SELECT erp.party_open_balance($1::uuid, 'c1', $2, 'party-1')::float8", tenantID, tc.side).Scan(&balance); err != nil {
				t.Fatal(err)
			}
			if balance != 0 {
				t.Fatalf("fully allocated %s balance = %v, want 0", tc.side, balance)
			}
		})
	}
}
