package plugincaps

import (
	"math"
	"testing"
)

func TestBuildReceiptStockItems(t *testing.T) {
	items, err := BuildReceiptStockItems(
		[]PurchaseReceiveLine{{ProductID: "p1", Quantity: 2, WarehouseID: "wh1"}},
		ReceiptStockOptions{ReferenceID: "ref-1", MovementType: "goods_receipt"},
	)
	if err != nil || len(items) != 1 || items[0].MovementType != "goods_receipt" {
		t.Fatalf("items=%+v err=%v", items, err)
	}
}

func TestBuildReceiptStockItems_DefaultWarehouse(t *testing.T) {
	items, err := BuildReceiptStockItems(
		[]PurchaseReceiveLine{{ProductID: "p1", Quantity: 1}},
		ReceiptStockOptions{ReferenceID: "ref-1", MovementType: "goods_receipt", DefaultWarehouseID: "wh-default"},
	)
	if err != nil || items[0].WarehouseID != "wh-default" {
		t.Fatalf("items=%+v err=%v", items, err)
	}
}

func TestBuildReceiptStockItems_Validation(t *testing.T) {
	if _, err := BuildReceiptStockItems(nil, ReceiptStockOptions{}); err == nil {
		t.Fatal("expected validation error")
	}
	if _, err := BuildReceiptStockItems([]PurchaseReceiveLine{{ProductID: "p1", WarehouseID: "w1", Quantity: 0.00001}}, ReceiptStockOptions{ReferenceID: "r1", MovementType: "goods_receipt"}); err == nil {
		t.Fatal("subprecision stock must not be posted as zero")
	}
}

func TestStockQuantityFitsScale(t *testing.T) {
	for _, q := range []float64{0, 0.0001, -0.0001, 0.1 + 0.2, 12345.6789} {
		if !StockQuantityFitsScale(q) {
			t.Fatalf("valid four decimal quantity %v was rejected", q)
		}
	}
	for _, q := range []float64{0.00001, -0.00001, 1.00001, 1e15, math.Inf(1), math.NaN()} {
		if StockQuantityFitsScale(q) {
			t.Fatalf("quantity %v exceeds stock precision", q)
		}
	}
}
