//go:build integration

package service_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// pick asks for units in a transaction of its own that stays open until the
// test ends or done is called, as the document that ships them would hold it.
func (f *invoiceStockFixture) pick(quantity float64) (units plugincaps.UnitPick, err error, done func()) {
	f.t.Helper()
	tx, beginErr := f.pool.Begin(f.ctx)
	if beginErr != nil {
		f.t.Fatal(beginErr)
	}
	done = func() { _ = tx.Rollback(context.WithoutCancel(f.ctx)) }
	f.t.Cleanup(done)
	units, err = f.svc.PickUnits(dbpkg.ContextWithTx(f.ctx, tx), plugincaps.UnitPickRequest{ProductID: f.product, Quantity: quantity})
	return units, err, done
}

// Serial numbers are chosen oldest first from the default warehouse, and one
// document's choice is never another's: the rows stay locked until the first
// document is done.
func TestPickUnitsChoosesTheOldestSerialsOnce(t *testing.T) {
	f := newInvoiceStockFixture(t)
	f.exec(`UPDATE products SET track_serial_numbers = true, name = 'Clippers' WHERE id = $1`, f.product)
	prefix := uuid.NewString()[:8]
	serial := func(n int) string { return fmt.Sprintf("%s-%d", prefix, n) }
	// Received 3, 1, 2: the order of their numbers is not the order they came in.
	for age, n := range []int{3, 1, 2} {
		f.exec(`INSERT INTO serial_numbers (id, tenant_id, company_id, product_id, warehouse_id, serial, status, created_at)
			VALUES ($5, $1::uuid, $2, $3, $4, $5, 'available', now() - make_interval(days => 10 - $6))`,
			f.tenantID, f.companyID, f.product, f.warehouse, serial(n), age)
	}
	f.exec(`INSERT INTO serial_numbers (id, tenant_id, company_id, product_id, warehouse_id, serial, status, created_at)
		VALUES ($5, $1::uuid, $2, $3, $4, $5, 'sold', now() - interval '30 days')`, f.tenantID, f.companyID, f.product, f.warehouse, prefix+"-sold")

	first, err, firstDone := f.pick(2)
	if err != nil {
		t.Fatal(err)
	}
	if first.WarehouseID != f.warehouse || !reflect.DeepEqual(first.SerialNumbers, []string{serial(3), serial(1)}) || first.Batches != nil {
		t.Fatalf("first document = %+v, want the two oldest from %s", first, f.warehouse)
	}
	second, err, _ := f.pick(1)
	if err != nil || !reflect.DeepEqual(second.SerialNumbers, []string{serial(2)}) {
		t.Fatalf("second document = %+v, %v; want the serial the first left", second, err)
	}
	_, err, _ = f.pick(1)
	if apperr.HTTPStatus(err) != 409 && apperr.HTTPStatus(err) != 422 {
		t.Fatalf("a third document with nothing left = %v, want a refusal", err)
	}
	if !strings.Contains(err.Error(), "Not enough Clippers with a serial number in stock: 1 needed, 0 there.") {
		t.Fatalf("shortfall = %v, want it to name the product", err)
	}
	// The first document fails: its serials are free again.
	firstDone()
	again, err, _ := f.pick(2)
	if err != nil || !reflect.DeepEqual(again.SerialNumbers, []string{serial(3), serial(1)}) {
		t.Fatalf("after the first document gave up = %+v, %v", again, err)
	}
	if _, err, _ := f.pick(4); err == nil || !strings.Contains(err.Error(), "4 needed") {
		t.Fatalf("more than the company has = %v", err)
	}
}

// The units chosen ship: an invoice whose line carries them is issued, where
// one that names none is refused.
func TestPickedUnitsShipOnAnInvoice(t *testing.T) {
	f := newInvoiceStockFixture(t)
	f.exec(`UPDATE products SET track_serial_numbers = true WHERE id = $1`, f.product)
	prefix := uuid.NewString()[:8]
	for n := 1; n <= 3; n++ {
		f.exec(`INSERT INTO serial_numbers (id, tenant_id, company_id, product_id, warehouse_id, serial, status, created_at)
			VALUES ($5, $1::uuid, $2, $3, $4, $5, 'available', now() - make_interval(days => 10 - $6))`,
			f.tenantID, f.companyID, f.product, f.warehouse, fmt.Sprintf("%s-%d", prefix, n), n)
	}
	invoice := f.document("sales", "sent")
	err := <-f.inTx(func(ctx context.Context) error {
		units, err := f.svc.PickUnits(ctx, plugincaps.UnitPickRequest{ProductID: f.product, Quantity: 2})
		if err != nil {
			return err
		}
		line := invoice["items"].([]any)[0].(map[string]any)
		line["warehouse_id"], line["serial_numbers"] = units.WarehouseID, units.SerialNumbers
		return f.svc.IssueInvoiceStock(ctx, invoice)
	})
	if err != nil {
		t.Fatal(err)
	}
	var sold []string
	rows, err := f.pool.Query(f.ctx, `SELECT serial FROM serial_numbers WHERE product_id = $1 AND status = 'sold' AND invoice_id = $2 ORDER BY serial`, f.product, invoice["id"])
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var sn string
		if err := rows.Scan(&sn); err != nil {
			t.Fatal(err)
		}
		sold = append(sold, sn)
	}
	if want := []string{prefix + "-1", prefix + "-2"}; !reflect.DeepEqual(sold, want) || f.onHand() != 98 {
		t.Fatalf("sold %v with %v on hand, want %v and 98", sold, f.onHand(), want)
	}
}

// Batches are chosen earliest expiry first, and too little that can be sold is
// refused in words that name the product.
func TestPickUnitsChoosesTheBatchesThatExpireFirst(t *testing.T) {
	f := newBatchFixture(t)
	f.exec(`UPDATE products SET name = 'Hair dye' WHERE id = $1`, f.product)
	f.move("goods_receipt", "gr-late", f.warehouse, 5, plugincaps.StockBatch{BatchNumber: "LATE", Quantity: 5, ExpiryDate: inDays(90)})
	f.move("goods_receipt", "gr-soon", f.warehouse, 4, plugincaps.StockBatch{BatchNumber: "SOON", Quantity: 4, ExpiryDate: inDays(10)})
	f.move("goods_receipt", "gr-old", f.warehouse, 3, plugincaps.StockBatch{BatchNumber: "EXPIRED", Quantity: 3, ExpiryDate: inDays(-1)})

	got, err, done := f.pick(6)
	if err != nil {
		t.Fatal(err)
	}
	want := []plugincaps.StockBatch{{BatchNumber: "SOON", Quantity: 4}, {BatchNumber: "LATE", Quantity: 2}}
	if got.WarehouseID != f.warehouse || !reflect.DeepEqual(got.Batches, want) || got.SerialNumbers != nil {
		t.Fatalf("picked %+v, want %v from %s", got, want, f.warehouse)
	}
	done()
	_, err, _ = f.pick(10)
	if err == nil || !strings.Contains(err.Error(), "Not enough Hair dye in a batch that can be sold: 10 needed, 9 there.") {
		t.Fatalf("more than can be sold = %v", err)
	}
}

// A product that is not tracked ships as a quantity: nothing is chosen, not
// even a warehouse, so its document goes on as it always did.
func TestPickUnitsChoosesNothingForAnUntrackedProduct(t *testing.T) {
	f := newInvoiceStockFixture(t)
	got, err, _ := f.pick(2)
	if err != nil || !reflect.DeepEqual(got, plugincaps.UnitPick{}) {
		t.Fatalf("picked %+v, %v; want nothing", got, err)
	}
}
