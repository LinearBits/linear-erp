//go:build integration

package service_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
)

// A transfer whose lines name serials in another order than an invoice does
// meets that invoice at every step without a deadlock.
func TestTransferAndInvoiceOfTheSameSerialsDoNotDeadlock(t *testing.T) {
	steps := []string{"create", "ship", "cancel", "receive"}
	for i, step := range steps {
		t.Run(step, func(t *testing.T) {
			f := newInvoiceStockFixture(t)
			f.exec(`UPDATE products SET track_serial_numbers = true WHERE id = $1`, f.product)
			shop := uuid.NewString()
			f.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Shop')`, shop, f.tenantID, f.companyID)
			// Rows are locked by id: 1, 2, 3. The transfer names 3, 2, 1.
			prefix := uuid.NewString()[:8]
			serial := func(n int) string { return fmt.Sprintf("%s-%d", prefix, n) }
			for n := 1; n <= 3; n++ {
				f.exec(`INSERT INTO serial_numbers (id, tenant_id, company_id, product_id, warehouse_id, serial, status)
					VALUES ($5, $1::uuid, $2, $3, $4, $5, 'available')`, f.tenantID, f.companyID, f.product, f.warehouse, serial(n))
			}
			transfer := types.CreateStockTransferRequest{ID: uuid.NewString(), FromWarehouseID: f.warehouse, ToWarehouseID: shop}
			for n := 3; n >= 1; n-- {
				transfer.Items = append(transfer.Items, types.CreateStockTransferLine{ProductID: f.product, Quantity: 1, SerialNumbers: []string{serial(n)}})
			}
			action := types.StockTransferActionRequest{TransferID: transfer.ID}
			run := map[string]func(context.Context) error{
				"create":  func(ctx context.Context) error { _, err := f.svc.CreateStockTransfer(ctx, transfer); return err },
				"ship":    func(ctx context.Context) error { _, err := f.svc.ShipStockTransfer(ctx, action); return err },
				"cancel":  func(ctx context.Context) error { _, err := f.svc.CancelStockTransfer(ctx, action); return err },
				"receive": func(ctx context.Context) error { _, err := f.svc.ReceiveStockTransfer(ctx, action); return err },
			}
			for _, before := range steps[:min(i, 2)] {
				if err := run[before](f.ctx); err != nil {
					t.Fatalf("%s: %v", before, err)
				}
				if before == "create" {
					f.exec(`UPDATE stock_transfer_items SET id = (4 - right(serial_numbers[1], 1)::int)::text || '-' || id WHERE stock_transfer_id = $1`, transfer.ID)
				}
			}
			invoice := f.document("sales", "sent")
			invoice["items"].([]any)[0].(map[string]any)["serial_numbers"] = []string{serial(1), serial(3)}

			hold, err := f.pool.Begin(f.ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = hold.Rollback(context.WithoutCancel(f.ctx)) }()
			if _, err := hold.Exec(f.ctx, `SELECT 1 FROM serial_numbers WHERE id = $1 FOR UPDATE`, serial(2)); err != nil {
				t.Fatal(err)
			}
			moved := f.inTx(run[step])
			f.waitForLockWaits(1)
			issued := f.inTx(func(ctx context.Context) error { return f.svc.IssueInvoiceStock(ctx, invoice) })
			f.waitForLockWaits(2)
			if err := hold.Rollback(f.ctx); err != nil {
				t.Fatal(err)
			}
			for name, done := range map[string]<-chan error{"transfer": moved, "invoice": issued} {
				err := <-done
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) {
					t.Errorf("the %s failed: %v", name, err)
				} else if name == "transfer" && err != nil {
					t.Errorf("%s: %v", step, err)
				}
			}
		})
	}
}

// inTx runs step in a transaction of its own, once: a deadlock comes back as
// an error, where the service would run the step again.
func (f *invoiceStockFixture) inTx(step func(context.Context) error) <-chan error {
	done := make(chan error, 1)
	go func() {
		tx, err := f.pool.BeginTx(f.ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			done <- err
			return
		}
		if err = step(dbpkg.ContextWithTx(f.ctx, tx)); err != nil {
			_ = tx.Rollback(f.ctx)
		} else {
			err = tx.Commit(f.ctx)
		}
		done <- err
	}()
	return done
}

func (f *invoiceStockFixture) waitForLockWaits(n int) {
	f.t.Helper()
	for range 1200 {
		var waiting int
		if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			f.t.Fatal(err)
		}
		if waiting >= n {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	f.t.Fatalf("never saw %d sessions waiting for a lock", n)
}
