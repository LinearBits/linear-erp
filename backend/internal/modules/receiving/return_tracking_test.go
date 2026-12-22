package receiving

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func (s *stubStore) ReturnTracking(context.Context, receiptScope, string, []returnTrackingMove) error {
	return errors.New("returns are not stubbed")
}

// returnStore holds one posted receipt for a supplier return.
type returnStore struct {
	*stubStore
	rec      lockedReceipt
	moves    []returnTrackingMove
	recorded []supplierReturn
	refuse   error
	// usedOn is the receipt another return of the same id was recorded on.
	usedOn string
}

func (s *returnStore) ReturnReceipt(context.Context, receiptScope, string, string) (string, error) {
	return s.usedOn, nil
}

func (s *returnStore) ReceiptOrderID(context.Context, receiptScope, string) (string, error) {
	return s.rec.PurchaseOrderID, nil
}

func (s *returnStore) LockReceipt(context.Context, receiptScope, string) (lockedReceipt, error) {
	return s.rec, nil
}

func (s *returnStore) RecordReturn(_ context.Context, _ receiptScope, _ string, lines []receiptLine, ret supplierReturn) error {
	s.rec.Lines = lines
	s.rec.Returns = append(s.rec.Returns, ret)
	s.recorded = append(s.recorded, ret)
	return nil
}

func (s *returnStore) ReturnTracking(_ context.Context, _ receiptScope, _ string, moves []returnTrackingMove) error {
	if s.refuse != nil {
		return s.refuse
	}
	s.moves = append(s.moves, moves...)
	return nil
}

func trackedReturnFixture() (*receivingFixture, *returnStore) {
	f := newReceivingFixture("received")
	store := &returnStore{stubStore: f.store, rec: lockedReceipt{
		receiptHead: receiptHead{ID: "r-1", Number: "GRN-1", WarehouseID: "wh-1", SupplierID: "v-1", SupplierName: "Acme",
			ReceivedAt: time.Now().Add(-48 * time.Hour)},
		Status: "received",
		Lines: []receiptLine{
			{ProductID: "p-1", WarehouseID: "wh-1", Quantity: 2, UnitCost: 10,
				Tracking: receivingtypes.Tracking{SerialNumbers: []string{"S1", "S2"}}},
			{ProductID: "p-2", WarehouseID: "wh-1", Quantity: 5, UnitCost: 4,
				Tracking: receivingtypes.Tracking{BatchNumber: "B1"}},
			{ProductID: "p-3", WarehouseID: "wh-1", Quantity: 1, UnitCost: 1},
		},
	}}
	f.port.receipts = store
	return f, store
}

func TestReturnToSupplierTakesSerialsAndBatchesOutOfStock(t *testing.T) {
	f, store := trackedReturnFixture()
	res, err := f.port.ReturnToSupplier(f.ctx, receivingtypes.ReturnToSupplierRequest{
		ReceiptID: "r-1", ReturnID: "ret-1",
		Lines: []receivingtypes.ReturnToSupplierLine{
			{ProductID: "p-1", Quantity: 1, SerialNumbers: []string{"S2"}},
			{ProductID: "p-2", Quantity: 3},
			{ProductID: "p-3", Quantity: 1},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Value != 23 {
		t.Fatalf("returned value = %v, want 23", res.Value)
	}
	if len(store.moves) != 1 {
		t.Fatalf("tracking moves = %+v, want the serial line only", store.moves)
	}
	serial := store.moves[0]
	if serial.ProductID != "p-1" || serial.WarehouseID != "wh-1" || !slices.Equal(serial.SerialNumbers, []string{"S2"}) {
		t.Fatalf("serial move = %+v", serial)
	}
	if len(f.inv.items) != 3 || f.inv.items[0].Delta != -1 || f.inv.items[1].Delta != -3 || len(f.inv.items[0].Batches) != 0 {
		t.Fatalf("stock items = %+v", f.inv.items)
	}
	if got := f.inv.items[1].Batches; len(got) != 1 || got[0].BatchNumber != "B1" || got[0].Quantity != 3 {
		t.Fatalf("batch line = %+v, want 3 units of B1", got)
	}
}

func TestReturnToSupplierRefusedTrackingPostsNothing(t *testing.T) {
	f, store := trackedReturnFixture()
	store.refuse = apperr.Conflict("serial number S1 is sold, not in stock; it cannot be sent back")
	_, err := f.port.ReturnToSupplier(f.ctx, receivingtypes.ReturnToSupplierRequest{
		ReceiptID: "r-1", ReturnID: "ret-1",
		Lines: []receivingtypes.ReturnToSupplierLine{{ProductID: "p-1", Quantity: 1, SerialNumbers: []string{"S1"}}},
	})
	if !apperr.IsConflict(err) {
		t.Fatalf("return of a sold serial = %v, want conflict", err)
	}
	if f.inv.calls != 0 || len(store.recorded) != 0 {
		t.Fatalf("a refused return moved stock (%d calls) or was recorded (%d)", f.inv.calls, len(store.recorded))
	}
}

func TestCheckReturnSerial(t *testing.T) {
	move := returnTrackingMove{ProductID: "p-1", WarehouseID: "wh-1"}
	cases := []struct {
		name string
		row  returnSerialRow
		ok   bool
	}{
		{"available here", returnSerialRow{productID: "p-1", warehouseID: "wh-1", status: "available"}, true},
		{"unknown", returnSerialRow{}, false},
		{"other product", returnSerialRow{productID: "p-2", warehouseID: "wh-1", status: "available"}, false},
		{"sold", returnSerialRow{productID: "p-1", warehouseID: "wh-1", status: "sold"}, false},
		{"already returned", returnSerialRow{productID: "p-1", warehouseID: "wh-1", status: "returned"}, false},
		{"moved away", returnSerialRow{productID: "p-1", warehouseID: "wh-2", status: "available"}, false},
	}
	for _, tc := range cases {
		if err := checkReturnSerial("S1", tc.row, move); (err == nil) != tc.ok {
			t.Fatalf("%s: err = %v", tc.name, err)
		}
	}
}

func TestPickReturnLinesTakesTheNamedReceiptLine(t *testing.T) {
	lines := []receiptLine{
		{PurchaseOrderLineID: "pl-1", ProductID: "p-1", Quantity: 4, Tracking: receivingtypes.Tracking{BatchNumber: "B1"}},
		{PurchaseOrderLineID: "pl-1", ProductID: "p-1", Quantity: 4, Tracking: receivingtypes.Tracking{BatchNumber: "B2"}},
		{ProductID: "p-2", Quantity: 1, Tracking: receivingtypes.Tracking{SerialNumbers: []string{"A"}}},
		{ProductID: "p-2", Quantity: 1, Tracking: receivingtypes.Tracking{SerialNumbers: []string{"B"}}},
	}
	second := 1
	picks, err := pickReturnLines([]receivingtypes.ReturnToSupplierLine{
		{PurchaseOrderLineID: "pl-1", Quantity: 2, Line: &second},
		{ProductID: "p-2", Quantity: 1, SerialNumbers: []string{"B"}},
	}, lines)
	if err != nil {
		t.Fatal(err)
	}
	if picks[0].Line != 1 || picks[1].Line != 3 {
		t.Fatalf("picks = %+v, want receipt lines 1 (batch B2) and 3 (serial B)", picks)
	}
	if !sameReturnLines(picks, []receivingtypes.ReturnToSupplierLine{
		{PurchaseOrderLineID: "pl-1", Quantity: 2, Line: &second},
		{ProductID: "p-2", Quantity: 1},
	}, lines) {
		t.Fatal("a retry naming the same receipt line is the same return")
	}
	first := 0
	if sameReturnLines(picks, []receivingtypes.ReturnToSupplierLine{
		{PurchaseOrderLineID: "pl-1", Quantity: 2, Line: &first},
		{ProductID: "p-2", Quantity: 1},
	}, lines) {
		t.Fatal("a retry naming another receipt line is a different return")
	}
	other := 2
	for _, bad := range []receivingtypes.ReturnToSupplierLine{
		{PurchaseOrderLineID: "pl-1", Quantity: 1, Line: &other},
		{PurchaseOrderLineID: "pl-1", Quantity: 5, Line: &second},
	} {
		if _, err := pickReturnLines([]receivingtypes.ReturnToSupplierLine{bad}, lines); !apperr.IsBadRequest(err) {
			t.Fatalf("pick %+v = %v, want refused", bad, err)
		}
	}
}

func TestBillWithoutReturnedTakesTheReturnedLineAfterAnEarlierReturnTookOneOff(t *testing.T) {
	// The draft bill lost receipt line 0 to an earlier return; the same
	// product is on lines 1 and 2 at two prices.
	lines := []receiptLine{
		{ProductID: "p-2", Quantity: 1, UnitCost: 7, ReturnedQuantity: 1, ReturnedValue: 7},
		{PurchaseOrderLineID: "pl-1", ProductID: "p-1", Quantity: 5, UnitCost: 10},
		{PurchaseOrderLineID: "pl-2", ProductID: "p-1", Quantity: 5, UnitCost: 12},
	}
	bill := []map[string]any{
		{"product_id": "p-1", "quantity": 5.0, "unit_price": 10.0, "subtotal": 50.0},
		{"product_id": "p-1", "quantity": 5.0, "unit_price": 12.0, "subtotal": 60.0},
	}
	items, err := billWithoutReturned(bill, lines, []returnedLine{{Line: 2, Quantity: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0]["quantity"] != 5.0 || items[1]["quantity"] != 3.0 || items[1]["subtotal"] != 36.0 {
		t.Fatalf("bill = %v, want the 12.00 line down to 3", items)
	}
	if at := billItemFor(bill, lines, 2); at < 0 || bill[at]["unit_price"] != 12.0 {
		t.Fatalf("credit note prices receipt line 2 from bill line %d, want the 12.00 one", at)
	}
}

func TestReturnToSupplierRefusesAReturnIDUsedOnAnotherReceipt(t *testing.T) {
	f, store := trackedReturnFixture()
	store.usedOn = "GRN-7"
	_, err := f.port.ReturnToSupplier(f.ctx, receivingtypes.ReturnToSupplierRequest{
		ReceiptID: "r-1", ReturnID: "ret-1",
		Lines: []receivingtypes.ReturnToSupplierLine{{ProductID: "p-3", Quantity: 1}},
	})
	if !apperr.IsConflict(err) {
		t.Fatalf("return id of another receipt = %v, want conflict", err)
	}
	if f.inv.calls != 0 || len(store.recorded) != 0 {
		t.Fatalf("a reused return id moved stock (%d calls) or was recorded (%d)", f.inv.calls, len(store.recorded))
	}
}
