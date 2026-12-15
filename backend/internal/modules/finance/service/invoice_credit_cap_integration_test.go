//go:build integration

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Two credit notes of one invoice issued at once each lock the invoice, then
// sum the notes already issued. Transactions run at repeatable read, where the
// second one's sum would miss the first note: writing the locked invoice makes
// the second fail to serialize (and be retried) instead of over-crediting.
func TestTouchCreditedInvoiceSerializesConcurrentCredits(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, invoiceID := uuid.NewString(), "inv-"+uuid.NewString()
	// Only the row matters here: its tenant, company and customer need not exist.
	setup, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := setup.Exec(ctx, `SET LOCAL session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if _, err := setup.Exec(ctx, `INSERT INTO invoices (id, tenant_id, company_id, invoice_type, customer_id, status, currency, total, amount_paid, balance_due)
		VALUES ($1, $2::uuid, 'co-test', 'sales', 'cust-test', 'draft', 'EGP', 100, 0, 100)`, invoiceID, tenantID); err != nil {
		t.Fatal(err)
	}
	if err := setup.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM invoices WHERE id = $1`, invoiceID) })

	begin := func() pgx.Tx {
		tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
		// The snapshot is taken by the transaction's first statement.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM invoices WHERE id = $1`, invoiceID); err != nil {
			t.Fatal(err)
		}
		return tx
	}
	first, second := begin(), begin()
	if err := touchCreditedInvoice(db.ContextWithTx(ctx, first), tenantID, invoiceID); err != nil {
		t.Fatal(err)
	}
	if err := first.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	err = touchCreditedInvoice(db.ContextWithTx(ctx, second), tenantID, invoiceID)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "40001" {
		t.Fatalf("second concurrent credit: err %v, want a serialization failure", err)
	}
}
