package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestGenericReservationWriteCannotChangeQuantity(t *testing.T) {
	repo := companyRepo()
	repo.Seed("StockReservation", map[string]any{
		"id": "h1", "tenant_id": "t1", "company_id": "c1",
		"product_id": "p1", "warehouse_id": "w1", "quantity": 3.0, "status": "active",
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-1", "tenant_id": "t1", "company_id": "c1",
		"product_id": "p1", "warehouse_id": "w1",
		"quantity_on_hand": 10.0, "quantity_reserved": 3.0, "quantity_available": 7.0,
	})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     crud.NewCRUDPort(repo),
		Registry: pluginkit.NewServiceRegistry(),
	})).(*DefaultService)
	ctx := adjustmentCtx("u1")
	if _, err := svc.Reservations().Create(ctx, map[string]any{
		"product_id": "p1", "warehouse_id": "w1", "quantity": 1, "status": "active",
	}); err == nil {
		t.Fatal("a generic create must be refused")
	}
	if _, err := svc.Reservations().Update(ctx, "h1", map[string]any{"quantity": 9}); err == nil {
		t.Fatal("a generic quantity change must be refused")
	}
	if _, err := svc.Reservations().Update(ctx, "h1", map[string]any{"status": "released"}); err == nil {
		t.Fatal("a generic release must be refused")
	}
	if _, err := svc.Reservations().Update(ctx, "h1", map[string]any{"reason": "layaway"}); err != nil {
		t.Fatalf("reason on a hold: %v", err)
	}
	if err := svc.Reservations().Delete(ctx, "h1"); err == nil {
		t.Fatal("a generic delete must be refused")
	}
	level, err := repo.Get(ctx, "StockLevel", "sl-1")
	if err != nil {
		t.Fatal(err)
	}
	if level["quantity_reserved"] != 3.0 {
		t.Fatalf("quantity_reserved = %v, want 3", level["quantity_reserved"])
	}
}
