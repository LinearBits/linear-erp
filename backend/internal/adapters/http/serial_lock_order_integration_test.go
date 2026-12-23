//go:build integration

package http_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// runInTx runs step in a transaction of its own, once: a deadlock comes back
// as an error, where the services would run the step again.
func runInTx(ctx context.Context, pool *pgxpool.Pool, step func(context.Context) error) <-chan error {
	done := make(chan error, 1)
	go func() {
		tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			done <- err
			return
		}
		if err = step(db.ContextWithTx(ctx, tx)); err != nil {
			_ = tx.Rollback(ctx)
		} else {
			err = tx.Commit(ctx)
		}
		done <- err
	}()
	return done
}

// waitForLockWaits returns once each of the running steps waits for a lock.
func waitForLockWaits(ctx context.Context, t *testing.T, pool *pgxpool.Pool, running ...<-chan error) {
	t.Helper()
	for range 1200 {
		for i, step := range running {
			select {
			case err := <-step:
				t.Fatalf("step %d ended without waiting for a lock: %v", i+1, err)
			default:
			}
		}
		var waiting int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting >= len(running) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("never saw %d sessions waiting for a lock", len(running))
}

// The till sells a serial that an invoice is shipping at the same moment. One
// of the two waits and is then refused; neither runs into a deadlock.
func TestTillAndInvoiceSellingOneSerialDoNotDeadlock(t *testing.T) {
	till := newTillFixture(t)
	ids := []string{uuid.NewString(), uuid.NewString()}
	slices.Sort(ids)
	phone, stand := ids[0], ids[1]
	for _, id := range ids {
		if _, err := till.db.Exec(till.ctx, `INSERT INTO products (id, tenant_id, company_id, name, price, sku, is_active, cost_price, track_inventory, track_serial_numbers)
			VALUES ($1, $2, $3, 'Lock ' || $1, 100, 'LOCK-' || $1, true, 0, true, $4)`, id, till.tenantID, till.companyID, id == phone); err != nil {
			t.Fatal(err)
		}
		if _, err := till.db.Exec(till.ctx, `INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available)
			VALUES (gen_random_uuid()::text, $1, $2, $3, $4, 5, 5)`, till.tenantID, till.companyID, id, testutil.SaleFixtureWarehouseID); err != nil {
			t.Fatal(err)
		}
	}
	serial := "LOCK-" + uuid.NewString()
	if _, err := till.db.Exec(till.ctx, `INSERT INTO serial_numbers (id, tenant_id, company_id, product_id, warehouse_id, serial, status)
		VALUES (gen_random_uuid()::text, $1, $2, $3, $4, $5, 'available')`, till.tenantID, till.companyID, phone, testutil.SaleFixtureWarehouseID, serial); err != nil {
		t.Fatal(err)
	}
	inventory := inventoryservice.NewService(till.services.deps)
	invoice := map[string]any{
		"id": uuid.NewString(), "tenant_id": till.tenantID, "company_id": till.companyID, "invoice_number": "INV-LOCK", "invoice_type": "sales", "status": "sent", "warehouse_id": testutil.SaleFixtureWarehouseID,
		"items": []any{
			map[string]any{"product_id": phone, "quantity": 1, "unit_price": 100, "serial_numbers": []string{serial}},
			map[string]any{"product_id": stand, "quantity": 1, "unit_price": 100},
		},
	}

	// Held up on its second product, the invoice has the phone's stock.
	hold, err := till.db.Begin(till.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(context.WithoutCancel(till.ctx)) }()
	if _, err := hold.Exec(till.ctx, `SELECT 1 FROM stock_levels WHERE product_id = $1 FOR UPDATE`, stand); err != nil {
		t.Fatal(err)
	}
	invoiced := runInTx(till.scoped, till.db, func(ctx context.Context) error { return inventory.IssueInvoiceStock(ctx, invoice) })
	waitForLockWaits(till.ctx, t, till.db, invoiced)
	sold := runInTx(till.scoped, till.db, func(ctx context.Context) error {
		req := till.cashSale(100, phone)
		req.Items[0].SerialNumbers = []string{serial}
		_, err := till.services.sales.ProcessSaleTransaction(ctx, req)
		return err
	})
	waitForLockWaits(till.ctx, t, till.db, invoiced, sold)
	if err := hold.Rollback(till.ctx); err != nil {
		t.Fatal(err)
	}
	invoiceErr, saleErr := <-invoiced, <-sold
	for name, err := range map[string]error{"invoice": invoiceErr, "sale": saleErr} {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "40P01" {
			t.Errorf("the %s ran into a deadlock: %v", name, err)
		}
	}
	if invoiceErr != nil || saleErr == nil {
		t.Fatalf("invoice = %v, sale = %v; want the invoice to ship the phone and the sale refused", invoiceErr, saleErr)
	}
}
