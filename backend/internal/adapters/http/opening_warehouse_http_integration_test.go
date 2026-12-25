//go:build integration

package http_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestOpeningWarehouseStockHTTPFlow(t *testing.T) {
	f, done := newInventoryFlow(t)
	defer done()
	product := uuid.NewString()
	if _, err := f.db.Exec(f.ctx, `INSERT INTO products (id, tenant_id, company_id, name, track_inventory, cost_price)
        VALUES ($1, $2, $3, 'Opening stock item', true, 0)`, product, f.tenantID, f.companyID); err != nil {
		t.Fatal(err)
	}
	newWarehouse := func() string {
		t.Helper()
		id := uuid.NewString()
		if _, err := f.db.Exec(f.ctx, `INSERT INTO warehouses (id, tenant_id, company_id, name)
            VALUES ($1, $2, $3, 'Opening ' || left($1, 8))`, id, f.tenantID, f.companyID); err != nil {
			t.Fatal(err)
		}
		return id
	}
	first, second := testutil.InventoryWarehouseID, newWarehouse()
	post := func(warehouse string, qty, rate float64) {
		t.Helper()
		id := uuid.NewString()
		f.mustCall("adjustStock", map[string]any{"id": id, "product_id": product, "warehouse_id": warehouse,
			"adjustment_type": "opening", "quantity": qty, "unit_cost": rate})
		if balance := f.onHand(product, warehouse); balance != qty {
			t.Fatalf("warehouse balance = %v, want %v", balance, qty)
		}
		response := f.mustCall("getWarehouseStock", map[string]any{"product_id": product, "warehouse_id": warehouse})
		rows, _ := response["items"].([]any)
		if len(rows) != 1 {
			t.Fatalf("warehouse count sheet = %v", response)
		}
		level := rows[0].(map[string]any)
		if level["quantity_on_hand"] != qty || level["quantity_available"] != qty || level["product_id"] != product || level["warehouse_id"] != warehouse {
			t.Fatalf("warehouse count sheet row = %v", level)
		}
		var moved, cost, value float64
		if err := f.db.QueryRow(f.ctx, `SELECT quantity,unit_cost,total_value FROM stock_movements WHERE reference_id=$1 AND warehouse_id=$2`,
			id, warehouse).Scan(&moved, &cost, &value); err != nil || moved != qty || cost != rate || value != qty*rate {
			t.Fatalf("movement quantity/cost/value = %v/%v/%v (%v), want %v/%v/%v", moved, cost, value, err, qty, rate, qty*rate)
		}
		journal := saleJournalNet(f.ctx, t, f.db, f.tenantID, f.companyID, "stock-adjustment:"+id)
		if journal["1200"] != qty*rate || journal["3900"] != -qty*rate {
			t.Fatalf("opening journal = %v", journal)
		}
	}
	post(first, 2, 1.125)
	post(second, 2, 3.125)
	var cost float64
	if err := f.db.QueryRow(f.ctx, `SELECT cost_price FROM products WHERE id=$1`, product).Scan(&cost); err != nil || cost != 2.125 {
		t.Fatalf("weighted product cost = %v (%v)", cost, err)
	}
	duplicate := f.call("adjustStock", map[string]any{"product_id": product, "warehouse_id": second, "adjustment_type": "opening", "quantity": 4, "unit_cost": 1})
	if duplicate.Code != http.StatusUnprocessableEntity || f.onHand(product, second) != 2 {
		t.Fatalf("duplicate opening = %d %s", duplicate.Code, duplicate.Body.String())
	}
	for _, payload := range []map[string]any{
		{"adjustment_type": "opening", "unit_cost": -1}, {"adjustment_type": "opening", "unit_cost": 1.12345}, {"adjustment_type": "found", "unit_cost": 7},
	} {
		warehouse := newWarehouse()
		payload["product_id"], payload["warehouse_id"], payload["quantity"] = product, warehouse, 1
		bad := f.call("adjustStock", payload)
		if bad.Code != http.StatusUnprocessableEntity || f.onHand(product, warehouse) != 0 {
			t.Fatalf("bad cost posted: %d %s", bad.Code, bad.Body.String())
		}
	}
	post(newWarehouse(), 4, 0)
	if err := f.db.QueryRow(f.ctx, `SELECT cost_price FROM products WHERE id=$1`, product).Scan(&cost); err != nil || cost != 1.0625 {
		t.Fatalf("cost after zero-value opening = %v (%v)", cost, err)
	}
}

func TestOpeningWarehouseLotsHTTPFlow(t *testing.T) {
	f, done := newInventoryFlow(t)
	defer done()
	product, warehouse := uuid.NewString(), testutil.InventoryWarehouseID
	if _, err := f.db.Exec(f.ctx, `INSERT INTO products (id,tenant_id,company_id,name,track_inventory,track_batches,cost_price)
        VALUES ($1,$2,$3,'Opening lots',true,true,0)`, product, f.tenantID, f.companyID); err != nil {
		t.Fatal(err)
	}
	post := func(lot string, quantity, rate float64) {
		t.Helper()
		id := uuid.NewString()
		f.mustCall("adjustStock", map[string]any{"id": id, "product_id": product, "warehouse_id": warehouse, "adjustment_type": "opening",
			"quantity": quantity, "unit_cost": rate, "batch_number": lot, "expiry_date": "2030-05-31"})
		var balance float64
		var expiry string
		if err := f.db.QueryRow(f.ctx, `SELECT quantity,to_char(expiry_date,'YYYY-MM-DD') FROM batches WHERE tenant_id=$1 AND company_id=$2 AND product_id=$3 AND batch_number=$4`,
			f.tenantID, f.companyID, product, lot).Scan(&balance, &expiry); err != nil || balance != quantity || expiry != "2030-05-31" {
			t.Fatalf("lot %s quantity/expiry = %v/%v (%v)", lot, balance, expiry, err)
		}
		journal := saleJournalNet(f.ctx, t, f.db, f.tenantID, f.companyID, "stock-adjustment:"+id)
		if journal["1200"] != quantity*rate || journal["3900"] != -quantity*rate {
			t.Fatalf("opening lot journal = %v", journal)
		}
	}
	refuse := func(lot, message string) {
		t.Helper()
		before := f.onHand(product, warehouse)
		resp := f.call("adjustStock", map[string]any{"product_id": product, "warehouse_id": warehouse, "adjustment_type": "opening", "quantity": 1, "unit_cost": 2, "batch_number": lot})
		if resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), message) || f.onHand(product, warehouse) != before {
			t.Fatalf("unexpected opening lot response %d %s", resp.Code, resp.Body.String())
		}
	}
	post("LOT-A", 2, 3)
	post("LOT-B", 2, 5)
	refuse("LOT-A", "already been entered for this batch")
	var cost float64
	if err := f.db.QueryRow(f.ctx, `SELECT cost_price FROM products WHERE id=$1`, product).Scan(&cost); err != nil || cost != 4 || f.onHand(product, warehouse) != 4 {
		t.Fatalf("opening lots cost %v (%v), on hand %v", cost, err, f.onHand(product, warehouse))
	}
	f.mustCall("adjustStock", map[string]any{"product_id": product, "warehouse_id": warehouse, "adjustment_type": "damaged", "quantity": 1, "batch_number": "LOT-A"})
	refuse("LOT-C", "before other stock activity")
	var movements, journals int
	if err := f.db.QueryRow(f.ctx, `
        SELECT count(*), count(j.id)
        FROM stock_movements m
        LEFT JOIN journals j ON j.dedupe_key = 'stock-adjustment:' || m.reference_id
            AND j.company_id = m.company_id AND j.status = 'posted'
        WHERE m.product_id = $1 AND m.warehouse_id = $2`,
		product, warehouse).Scan(&movements, &journals); err != nil || movements != 3 || journals != 3 {
		t.Fatalf("lot movements/journals = %d/%d (%v)", movements, journals, err)
	}
}

func TestOpeningWarehouseBatchExpiryHTTPFlow(t *testing.T) {
	f, done := newInventoryFlow(t)
	defer done()
	product := uuid.NewString()
	if _, err := f.db.Exec(f.ctx, `INSERT INTO products (id,tenant_id,company_id,name,track_inventory,track_batches,cost_price)
        VALUES ($1,$2,$3,'Batch expiry',true,true,1)`, product, f.tenantID, f.companyID); err != nil {
		t.Fatal(err)
	}
	first, second := testutil.InventoryWarehouseID, uuid.NewString()
	if _, err := f.db.Exec(f.ctx, `INSERT INTO warehouses (id,tenant_id,company_id,name) VALUES ($1,$2,$3,'Expiry ' || left($1,8))`, second, f.tenantID, f.companyID); err != nil {
		t.Fatal(err)
	}
	opening := func(lot, warehouse, expiry string) map[string]any {
		return map[string]any{"product_id": product, "warehouse_id": warehouse, "adjustment_type": "opening", "quantity": 2, "unit_cost": 1, "batch_number": lot, "expiry_date": expiry}
	}
	const day = "2030-05-31"
	f.mustCall("adjustStock", opening("KNOWN", first, day))
	refused := f.call("adjustStock", opening("KNOWN", second, "2030-06-01"))
	if refused.Code != http.StatusConflict || f.onHand(product, second) != 0 {
		t.Fatalf("different printed expiry = %d, %s", refused.Code, refused.Body.String())
	}
	f.mustCall("adjustStock", opening("KNOWN", second, day))
	f.mustCall("adjustStock", opening("UNDATED", first, ""))
	f.mustCall("adjustStock", opening("UNDATED", second, day))
	found := map[string]any{"product_id": product, "warehouse_id": first, "adjustment_type": "found", "quantity": 1, "batch_number": "KNOWN", "expiry_date": day}
	f.mustCall("adjustStock", found)
	rows, err := f.db.Query(f.ctx, `SELECT batch_number,expiry_date::text,quantity FROM batches WHERE product_id=$1 ORDER BY batch_number`, product)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	quantities := map[string]float64{}
	for rows.Next() {
		var lot, stored string
		var quantity float64
		if err := rows.Scan(&lot, &stored, &quantity); err != nil {
			t.Fatal(err)
		}
		if stored != day {
			t.Fatalf("%s expiry = %s", lot, stored)
		}
		quantities[lot] = quantity
	}
	if err := rows.Err(); err != nil || quantities["KNOWN"] != 5 || quantities["UNDATED"] != 4 {
		t.Fatalf("batch balances = %v (%v)", quantities, err)
	}
	sellable := f.mustCall("getSellableTracking", map[string]any{"product_id": product, "warehouse_id": second, "quantity": 3})
	batches, _ := sellable["batches"].([]any)
	if len(batches) != 2 || batches[0].(map[string]any)["quantity"] != 2.0 || batches[1].(map[string]any)["suggested_quantity"] != 1.0 {
		t.Fatalf("sellable in the second warehouse = %v", sellable)
	}
	traced := f.mustCall("getBatchTrace", map[string]any{"batch_id": batches[0].(map[string]any)["batch_id"]})
	if places, _ := traced["places"].([]any); len(places) != 2 {
		t.Fatalf("batch trace = %v", traced)
	}
	f.mustCall("setBatchHold", map[string]any{"batch_id": batches[0].(map[string]any)["batch_id"], "hold": true, "reason": "recall"})
	if held := f.mustCall("getSellableTracking", map[string]any{"product_id": product, "warehouse_id": second}); len(held["batches"].([]any)) != 1 {
		t.Fatalf("a held batch is still offered: %v", held)
	}
}

func TestBatchExpiryCalendarMigration(t *testing.T) {
	pool, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `
        SET LOCAL TIME ZONE 'America/Chicago';
        CREATE TEMP TABLE batches(id text, tenant_id text, company_id text, product_id text, batch_number text, expiry_date timestamptz);
        CREATE TEMP TABLE goods_receipts(id text, tenant_id text, company_id text, status text, created_at timestamptz, items jsonb);
        INSERT INTO batches VALUES
          ('adjustment','t','c','p','A','2030-05-31 00:00:00+00'),
          ('receipt','t','c','p','B','2030-05-31 00:00:00+14'),
          ('local','t','c','p','C','2030-05-31 00:00:00-05'),
          ('undated','t','c','p','D',NULL);
        INSERT INTO goods_receipts VALUES ('r','t','c','received',now(),
          '[{"product_id":"p","batch_number":"B","expiry_date":"2030-05-31"}]');`); err != nil {
		t.Fatal(err)
	}
	// Consolidated from 20261202213500_erp_batch_expiry_calendar_date.sql
	migration := `
CREATE TEMP TABLE erp_batch_receipt_expiries ON COMMIT DROP AS
SELECT DISTINCT ON (b.id) b.id, candidate.day
FROM goods_receipts r
CROSS JOIN LATERAL jsonb_array_elements(
    CASE WHEN jsonb_typeof(r.items) = 'array' THEN r.items ELSE '[]'::jsonb END
) item
JOIN batches b ON b.tenant_id = r.tenant_id AND b.company_id = r.company_id
    AND b.product_id = item->>'product_id' AND b.batch_number = item->>'batch_number'
CROSS JOIN LATERAL (VALUES
    ((b.expiry_date AT TIME ZONE 'UTC')::date - 1),
    ((b.expiry_date AT TIME ZONE 'UTC')::date),
    ((b.expiry_date AT TIME ZONE 'UTC')::date + 1)
) candidate(day)
WHERE b.expiry_date IS NOT NULL AND r.status = 'received'
    AND item->>'expiry_date' = to_char(candidate.day, 'YYYY-MM-DD')
    AND abs(extract(epoch FROM (b.expiry_date AT TIME ZONE 'UTC') - candidate.day::timestamp)) <= 14 * 3600
ORDER BY b.id, r.created_at, r.id;

ALTER TABLE batches ALTER COLUMN expiry_date TYPE date USING
    CASE WHEN (expiry_date AT TIME ZONE 'UTC')::time = time '00:00'
         THEN (expiry_date AT TIME ZONE 'UTC')::date
         ELSE expiry_date::date END;

UPDATE batches b
SET expiry_date = r.day
FROM erp_batch_receipt_expiries r
WHERE b.id = r.id AND b.expiry_date IS DISTINCT FROM r.day;`
	if _, err := tx.Exec(ctx, migration); err != nil {
		t.Fatal(err)
	}
	for _, zone := range []string{"America/Chicago", "Pacific/Kiritimati"} {
		if _, err := tx.Exec(ctx, `SELECT set_config('TimeZone',$1,true)`, zone); err != nil {
			t.Fatal(err)
		}
		var dated, undated int
		if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE pg_typeof(expiry_date)='date'::regtype AND expiry_date::text='2030-05-31'),
            count(*) FILTER (WHERE id='undated' AND expiry_date IS NULL) FROM batches`).Scan(&dated, &undated); err != nil || dated != 3 || undated != 1 {
			t.Fatalf("expiry conversion in %s: dated=%d undated=%d (%v)", zone, dated, undated, err)
		}
	}
}
