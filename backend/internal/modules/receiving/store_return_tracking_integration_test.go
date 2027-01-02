//go:build integration

package receiving

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestReturnTrackingMarksSerials(t *testing.T) {
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	tenantID, companyID := uuid.NewString(), "rtn-"+uuid.NewString()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	product, wh, wh2 := "p-"+companyID, "wh-"+companyID, "wh2-"+companyID
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Return Test')`, tenantID)
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Return Test', 'USD')`, companyID, tenantID)
	exec(`INSERT INTO products (id, tenant_id, company_id, name) VALUES ($1, $2::uuid, $3, 'Scanner')`,
		product, tenantID, companyID)
	exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $3::uuid, $4, 'Main'), ($2, $3::uuid, $4, 'Shop')`,
		wh, wh2, tenantID, companyID)
	for sn, state := range map[string][2]string{"S1": {"available", wh}, "S2": {"available", wh}, "S3": {"sold", wh}, "S4": {"available", wh2}} {
		exec(`INSERT INTO serial_numbers (id, tenant_id, company_id, product_id, warehouse_id, serial, status)
			VALUES (gen_random_uuid()::text, $1::uuid, $2, $3, $4, $5, $6)`, tenantID, companyID, product, state[1], sn, state[0])
	}

	store := &postgresGoodsReceiptStore{pool: pool}
	scope := receiptScope{TenantID: tenantID, CompanyID: companyID}
	tctx := db.ContextWithTx(ctx, tx)
	sp := func(name string) {
		t.Helper()
		exec("SAVEPOINT " + name)
	}
	rollbackTo := func(name string) {
		t.Helper()
		exec("ROLLBACK TO SAVEPOINT " + name)
	}

	for _, sn := range []string{"S3", "S4"} {
		sp("refused")
		err := store.ReturnTracking(tctx, scope, "ret-x", []returnTrackingMove{{ProductID: product, WarehouseID: wh, SerialNumbers: []string{sn}}})
		if !apperr.IsConflict(err) {
			t.Fatalf("returning serial %s = %v, want conflict", sn, err)
		}
		rollbackTo("refused")
	}
	if err := store.ReturnTracking(tctx, scope, "ret-1", []returnTrackingMove{
		{ProductID: product, WarehouseID: wh, SerialNumbers: []string{"S1", "S2"}},
	}); err != nil {
		t.Fatal(err)
	}
	var returned int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM serial_numbers WHERE company_id = $1 AND status = 'returned'
		AND raw_payload->>'supplier_return_id' = 'ret-1'`, companyID).Scan(&returned); err != nil || returned != 2 {
		t.Fatalf("returned serials = %d (%v), want 2", returned, err)
	}
}

// A supplier return and a sale of the same serials lock them in one order.
func TestReturnTrackingLocksSerialsInOneOrder(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), "rto-"+uuid.NewString()
	product, wh := "p-"+companyID, "wh-"+companyID
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(context.WithoutCancel(ctx), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Return Order')`, tenantID)
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Return Order', 'USD')`, companyID, tenantID)
	exec(`INSERT INTO products (id, tenant_id, company_id, name) VALUES ($1, $2::uuid, $3, 'Scanner')`, product, tenantID, companyID)
	exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2::uuid, $3, 'Main')`, wh, tenantID, companyID)
	t.Cleanup(func() {
		for _, table := range []string{"serial_numbers", "warehouses", "products", "companies"} {
			exec(`DELETE FROM `+table+` WHERE tenant_id = $1::uuid`, tenantID)
		}
		exec(`DELETE FROM tenants WHERE id = $1::uuid`, tenantID)
	})
	// By id the rows are C, B, A; by number and by line A, B, C.
	serials := []string{"A", "B", "C"}
	for i, sn := range serials {
		exec(`INSERT INTO serial_numbers (id, tenant_id, company_id, product_id, warehouse_id, serial, status)
			VALUES ($1, $2::uuid, $3, $4, $5, $6, 'available')`, fmt.Sprintf("%d-%s", 3-i, companyID), tenantID, companyID, product, wh, sn)
	}
	begin := func() pgx.Tx {
		t.Helper()
		tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = tx.Rollback(context.WithoutCancel(ctx)) })
		return tx
	}
	const lockByID = `SELECT count(*) FROM (SELECT 1 FROM serial_numbers WHERE company_id = $1 AND serial = ANY($2) ORDER BY id FOR UPDATE) locked`
	waits := func(n int) {
		t.Helper()
		for range 200 {
			var waiting int
			if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting >= n {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatalf("never saw %d sessions waiting for a lock", n)
	}
	var n int
	hold := begin()
	if err := hold.QueryRow(ctx, lockByID, companyID, []string{"B"}).Scan(&n); err != nil {
		t.Fatal(err)
	}
	sale, back := begin(), begin()
	returned, sold := make(chan error, 1), make(chan error, 1)
	go func() {
		err := (&postgresGoodsReceiptStore{pool: pool}).ReturnTracking(db.ContextWithTx(ctx, back), receiptScope{TenantID: tenantID, CompanyID: companyID}, "ret-1",
			[]returnTrackingMove{{ProductID: product, WarehouseID: wh, SerialNumbers: []string{"A", "B"}}, {ProductID: product, WarehouseID: wh, SerialNumbers: []string{"C"}}})
		if err == nil {
			err = back.Commit(ctx)
		}
		returned <- err
	}()
	waits(1)
	go func() {
		var n int
		sold <- sale.QueryRow(ctx, lockByID, companyID, []string{"A", "C"}).Scan(&n)
	}()
	waits(2)
	if err := hold.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if returnErr, saleErr := <-returned, <-sold; returnErr != nil || saleErr != nil {
		t.Fatalf("return = %v, sale = %v; want both to get their serials in turn", returnErr, saleErr)
	}
}

func TestPurchaseBillHistory_ExcludesReturnedQuantities(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	tenantID, companyID := uuid.NewString(), "pbh-"+uuid.NewString()
	poID := "po-" + companyID
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Bill History Test')`, tenantID)
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Bill History Test', 'USD')`, companyID, tenantID)
	exec(`INSERT INTO vendors (id, tenant_id, company_id, name, status) VALUES ($1, $2::uuid, $3, 'Acme', 'active')`, "v-"+companyID, tenantID, companyID)
	exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2::uuid, $3, 'Main')`, "wh-"+companyID, tenantID, companyID)
	exec(`INSERT INTO purchase_orders (id, tenant_id, company_id, order_number, supplier_id, status) VALUES ($1, $2::uuid, $3, 'PO-PBH', $4, 'partially_received')`,
		poID, tenantID, companyID, "v-"+companyID)
	exec(`INSERT INTO goods_receipts (id, tenant_id, company_id, grn_number, receipt_number, purchase_order_id, supplier_id, warehouse_id, status, items)
		VALUES ($1, $2::uuid, $3, 'GRN-PBH-1', 'GRN-PBH-1', $4, $5, $6, 'received', $7::jsonb)`,
		"grn-1-"+companyID, tenantID, companyID, poID, "v-"+companyID, "wh-"+companyID,
		`[{"po_line_id":"l-partial","quantity":10,"unit_cost":50,"bill_amount":500,"returned_quantity":4,"returned_value":200},{"po_line_id":"l-full","quantity":5,"unit_cost":20,"bill_amount":100,"returned_quantity":5,"returned_value":100}]`)

	history, err := (&postgresGoodsReceiptStore{pool: pool}).PurchaseBillHistory(
		db.ContextWithTx(ctx, tx),
		receiptScope{TenantID: tenantID, CompanyID: companyID},
		poID, 2,
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := history["l-partial"]; got.Quantity != 6 || got.Amount != 300 {
		t.Fatalf("partial return history = %+v, want {Quantity:6 Amount:300}", got)
	}
	if got := history["l-full"]; got.Quantity != 0 || got.Amount != 0 {
		t.Fatalf("full return history = %+v, want {Quantity:0 Amount:0}", got)
	}
}
