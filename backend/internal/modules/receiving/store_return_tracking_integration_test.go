//go:build integration

package receiving

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestReturnTrackingMarksSerialsAndDrainsBatches(t *testing.T) {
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
	product, other, wh, wh2 := "p-"+companyID, "p2-"+companyID, "wh-"+companyID, "wh2-"+companyID
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Return Test')`, tenantID)
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Return Test', 'USD')`, companyID, tenantID)
	exec(`INSERT INTO products (id, tenant_id, company_id, name) VALUES ($1, $3::uuid, $4, 'Scanner'), ($2, $3::uuid, $4, 'Milk')`,
		product, other, tenantID, companyID)
	exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $3::uuid, $4, 'Main'), ($2, $3::uuid, $4, 'Shop')`,
		wh, wh2, tenantID, companyID)
	for sn, state := range map[string][2]string{"S1": {"available", wh}, "S2": {"available", wh}, "S3": {"sold", wh}, "S4": {"available", wh2}} {
		exec(`INSERT INTO serial_numbers (id, tenant_id, company_id, product_id, warehouse_id, serial, status)
			VALUES (gen_random_uuid()::text, $1::uuid, $2, $3, $4, $5, $6)`, tenantID, companyID, product, state[1], sn, state[0])
	}
	exec(`INSERT INTO batches (id, tenant_id, company_id, product_id, batch_number, quantity, status)
		VALUES (gen_random_uuid()::text, $1::uuid, $2, $3, 'B1', 5, 'active')`, tenantID, companyID, other)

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
		err := store.ReturnTracking(tctx, scope, "ret-x", []returnTrackingMove{{ProductID: product, WarehouseID: wh, SerialNumbers: []string{sn}, Quantity: 1}})
		if !apperr.IsConflict(err) {
			t.Fatalf("returning serial %s = %v, want conflict", sn, err)
		}
		rollbackTo("refused")
	}
	sp("batch")
	if err := store.ReturnTracking(tctx, scope, "ret-x", []returnTrackingMove{{ProductID: other, WarehouseID: wh, BatchNumber: "B1", Quantity: 6}}); !apperr.IsConflict(err) {
		t.Fatalf("returning more than the batch holds = %v, want conflict", err)
	}
	rollbackTo("batch")

	if err := store.ReturnTracking(tctx, scope, "ret-1", []returnTrackingMove{
		{ProductID: product, WarehouseID: wh, SerialNumbers: []string{"S1", "S2"}, Quantity: 2},
		{ProductID: other, WarehouseID: wh, BatchNumber: "B1", Quantity: 5},
	}); err != nil {
		t.Fatal(err)
	}
	var returned int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM serial_numbers WHERE company_id = $1 AND status = 'returned'
		AND raw_payload->>'supplier_return_id' = 'ret-1'`, companyID).Scan(&returned); err != nil || returned != 2 {
		t.Fatalf("returned serials = %d (%v), want 2", returned, err)
	}
	var qty float64
	var status string
	if err := tx.QueryRow(ctx, `SELECT quantity::float8, status FROM batches WHERE company_id = $1 AND batch_number = 'B1'`, companyID).Scan(&qty, &status); err != nil {
		t.Fatal(err)
	}
	if qty != 0 || status != "depleted" {
		t.Fatalf("batch after return = %v %s, want 0 depleted", qty, status)
	}
}
