package service

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Choosing units reads the product first: one that keeps no stock, or is not
// tracked, gets nothing chosen, and what the caller named is kept. The units
// themselves are chosen in the database (unit_pick_integration_test.go).
func TestPickUnitsLeavesUntrackedProductsAlone(t *testing.T) {
	repo := companyRepo()
	repo.Seed("Warehouse", map[string]any{"id": "w-shop", "tenant_id": "t1", "company_id": "c1", "name": "Shop"})
	product := func(id string, more map[string]any) {
		row := map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "name": strings.ToUpper(id[:1]) + id[1:]}
		for k, v := range more {
			row[k] = v
		}
		repo.Seed("Product", row)
	}
	product("soap", map[string]any{"track_inventory": true})
	product("advice", map[string]any{"product_type": "service", "track_serial_numbers": true})
	product("phone", map[string]any{"track_inventory": true, "track_serial_numbers": true})
	product("vaccine", map[string]any{"track_inventory": true, "track_serial_numbers": true, "track_batches": true})
	svc := NewService(inventoryTestDeps(crud.NewCRUDPort(repo))).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	named := plugincaps.UnitPick{WarehouseID: " w-shop ", SerialNumbers: []string{"S1"}}

	for _, id := range []string{"soap", "advice", "gone", ""} {
		got, err := svc.PickUnits(ctx, plugincaps.UnitPickRequest{ProductID: id, Quantity: 1})
		if err != nil || !reflect.DeepEqual(got, plugincaps.UnitPick{}) {
			t.Errorf("%q: %+v, %v; want nothing chosen", id, got, err)
		}
	}
	// What the user named reaches the document, which checks it.
	got, err := svc.PickUnits(ctx, plugincaps.UnitPickRequest{ProductID: "soap", Quantity: 1, Named: named})
	if err != nil || got.WarehouseID != "w-shop" || !reflect.DeepEqual(got.SerialNumbers, []string{"S1"}) {
		t.Fatalf("named units of an untracked product: %+v, %v", got, err)
	}
	got, err = svc.PickUnits(ctx, plugincaps.UnitPickRequest{ProductID: "phone", Quantity: 1, Named: named})
	if err != nil || got.WarehouseID != "w-shop" || !reflect.DeepEqual(got.SerialNumbers, []string{"S1"}) || got.Batches != nil {
		t.Fatalf("named serials of a tracked product: %+v, %v", got, err)
	}

	for _, quantity := range []float64{0, -1} {
		if _, err := svc.PickUnits(ctx, plugincaps.UnitPickRequest{ProductID: "phone", Quantity: quantity}); !apperr.IsBadRequest(err) {
			t.Errorf("a quantity of %v: %v", quantity, err)
		}
	}
	shop := plugincaps.UnitPick{WarehouseID: "w-shop"}
	if _, err := svc.PickUnits(ctx, plugincaps.UnitPickRequest{ProductID: "phone", Quantity: 1.5, Named: shop}); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "Phone") {
		t.Fatalf("half a serial-tracked unit: %v", err)
	}
	// Serials are chosen under a lock, which needs the caller's transaction.
	if _, err := svc.PickUnits(ctx, plugincaps.UnitPickRequest{ProductID: "phone", Quantity: 1, Named: shop}); err == nil || apperr.IsBadRequest(err) {
		t.Fatalf("choosing serials outside a transaction: %v", err)
	}
	if _, err := svc.PickUnits(ctx, plugincaps.UnitPickRequest{ProductID: "vaccine", Quantity: 1, Named: named}); !apperr.IsBadRequest(err) ||
		!strings.Contains(err.Error(), "Vaccine is tracked by serial number and by batch") {
		t.Fatalf("a product tracked both ways without its batches: %v", err)
	}
	both := named
	both.Batches = []plugincaps.StockBatch{{BatchNumber: "B1", Quantity: 1}}
	if got, err := svc.PickUnits(ctx, plugincaps.UnitPickRequest{ProductID: "vaccine", Quantity: 1, Named: both}); err != nil || !reflect.DeepEqual(got.Batches, both.Batches) {
		t.Fatalf("a product tracked both ways with everything named: %+v, %v", got, err)
	}
}
