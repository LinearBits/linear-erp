package service

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type invalidTransferTx struct{ db.TxManager }

func (invalidTransferTx) WithTx(context.Context, db.TxFunc) error {
	return errors.New("invalid quantity reached transaction")
}

func TestStockTransferRejectsNonFiniteOrOverflowedQuantitiesBeforeTransaction(t *testing.T) {
	svc := &DefaultService{txMgr: invalidTransferTx{}}
	ctx := testutil.AdminContext(t)
	for _, tc := range []struct {
		name       string
		quantities []float64
	}{
		{"NaN", []float64{math.NaN()}},
		{"positive infinity", []float64{math.Inf(1)}},
		{"negative infinity", []float64{math.Inf(-1)}},
		{"combined overflow", []float64{math.MaxFloat64, math.MaxFloat64}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := types.CreateStockTransferRequest{FromWarehouseID: "source", ToWarehouseID: "destination"}
			for _, quantity := range tc.quantities {
				req.Items = append(req.Items, types.CreateStockTransferLine{ProductID: "product-1", Quantity: quantity})
			}
			if _, err := svc.CreateStockTransfer(ctx, req); err == nil || !apperr.IsClientStatus(err) {
				t.Fatalf("invalid quantities must fail validation before a transaction, got %v", err)
			}
		})
	}
}

func TestLoadStockTransferLinesRejectsIncompleteRecords(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		patch map[string]any
		row   bool
	}{
		{name: "no lines"},
		{name: "missing product", row: true, patch: map[string]any{"product_id": ""}},
		{name: "malformed quantity", row: true, patch: map[string]any{"quantity": "unknown"}},
		{name: "zero quantity", row: true, patch: map[string]any{"quantity": 0.0}},
		{name: "malformed received", row: true, patch: map[string]any{"received_quantity": "unknown"}},
		{name: "received exceeds shipped", row: true, patch: map[string]any{"received_quantity": 4.0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			if tc.row {
				row := map[string]any{"id": "line-1", "tenant_id": "t1", "company_id": "c1", "stock_transfer_id": "transfer-1", "product_id": "product-1", "quantity": 3.0}
				for key, value := range tc.patch {
					row[key] = value
				}
				repo.Seed("StockTransferItem", row)
			}
			if _, err := loadStockTransferLines(ctx, crud.NewCRUDPort(repo), resolved, "transfer-1"); err == nil {
				t.Fatal("invalid transfer lines were accepted")
			}
		})
	}
}

func TestRecordStockTransferReceiptRejectsDuplicateLines(t *testing.T) {
	received := []types.StockTransferReceiptLine{{ItemID: "line-1", ReceivedQuantity: 1}, {ItemID: "line-1", ReceivedQuantity: 2}}
	if err := (&DefaultService{}).recordStockTransferReceipt(context.Background(), nil, received); err == nil {
		t.Fatal("duplicate received line was accepted")
	}
}

func TestRecordStockTransferReceiptRejectsUnknownLineBeforeWriting(t *testing.T) {
	lines := []stockTransferLine{{id: "line-1", shipped: 2}}
	received := []types.StockTransferReceiptLine{{ItemID: "line-other", ReceivedQuantity: 1}}
	if err := (&DefaultService{}).recordStockTransferReceipt(context.Background(), lines, received); err == nil {
		t.Fatal("unknown received line was accepted")
	}
}

func TestValidateTransferShipmentMatchesEveryLineAndSource(t *testing.T) {
	lines := []stockTransferLine{{productID: "p1", shipped: 2}, {productID: "p1", shipped: 1}, {productID: "p2", shipped: 4}}
	valid := map[types.StockKey]transferShipment{
		stockLineKey("p1", ""): {quantity: -3, warehouseID: "w-src"},
		stockLineKey("p2", ""): {quantity: -4, warehouseID: "w-src"},
	}
	if err := validateTransferShipment("transfer-1", "w-src", lines, valid); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		shipment map[types.StockKey]transferShipment
	}{
		{"missing movement", map[types.StockKey]transferShipment{stockLineKey("p1", ""): valid[stockLineKey("p1", "")]}},
		{"wrong quantity", map[types.StockKey]transferShipment{stockLineKey("p1", ""): {quantity: -2, warehouseID: "w-src"}, stockLineKey("p2", ""): valid[stockLineKey("p2", "")]}},
		{"wrong warehouse", map[types.StockKey]transferShipment{stockLineKey("p1", ""): {quantity: -3, warehouseID: "w-dst"}, stockLineKey("p2", ""): valid[stockLineKey("p2", "")]}},
		{"extra movement", map[types.StockKey]transferShipment{stockLineKey("p1", ""): valid[stockLineKey("p1", "")], stockLineKey("p2", ""): valid[stockLineKey("p2", "")], stockLineKey("p3", ""): {quantity: -1, warehouseID: "w-src"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateTransferShipment("transfer-1", "w-src", lines, tc.shipment); err == nil {
				t.Fatal("mismatched shipment was accepted")
			}
		})
	}
}

func TestTransferSettlementKeepsDistinctProductAndVariantIDs(t *testing.T) {
	lines := []stockTransferLine{
		{productID: "p|a", variantID: "x", shipped: 2},
		{productID: "p", variantID: "a|x", shipped: 1},
	}
	shipments := map[types.StockKey]transferShipment{
		stockLineKey("p|a", "x"): {quantity: -2, warehouseID: "source"},
		stockLineKey("p", "a|x"): {quantity: -1, warehouseID: "source"},
	}
	if err := validateTransferShipment("transfer", "source", lines, shipments); err != nil {
		t.Fatalf("stock identities collided: %v", err)
	}
}

func TestStockTransferRejectsCorruptShipmentBeforeSettlement(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := svc.ShipStockTransfer(ctx, types.StockTransferActionRequest{TransferID: "st-1"}); err != nil {
		t.Fatal(err)
	}
	movements, _, err := repo.List(ctx, "StockMovement", map[string]any{"reference_id": "st-1", "movement_type": "transfer_out"}, 10, 0)
	if err != nil || len(movements) != 1 {
		t.Fatalf("outbound movement: %v, %v", movements, err)
	}
	if _, err := repo.Update(ctx, "StockMovement", movements[0]["id"].(string), map[string]any{"quantity": -3.0}); err != nil {
		t.Fatal(err)
	}
	for _, action := range []struct {
		name string
		call func(context.Context, types.StockTransferActionRequest) (*types.StockTransferActionResponse, error)
	}{
		{"receive", svc.ReceiveStockTransfer},
		{"cancel", svc.CancelStockTransfer},
	} {
		t.Run(action.name, func(t *testing.T) {
			if _, err := action.call(ctx, types.StockTransferActionRequest{TransferID: "st-1"}); err == nil {
				t.Fatal("settlement accepted an outbound movement that does not match the lines")
			}
		})
	}
	if onHand(t, repo, "sl-src") != 6 || onHand(t, repo, "sl-dst") != 0 {
		t.Fatal("rejected settlement moved stock")
	}
}
