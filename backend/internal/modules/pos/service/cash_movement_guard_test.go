package service

import (
	"context"
	"testing"
)

func TestGenericCashMovementWritesAreGuarded(t *testing.T) {
	if err := rejectCashMovementCreate(context.Background(), map[string]any{"amount": 10, "movement_type": "drop"}); err == nil {
		t.Fatal("generic create must be refused")
	}
	if err := rejectCashMovementUpdate(context.Background(), map[string]any{"amount": 1}); err == nil {
		t.Fatal("update must be refused")
	}
	if err := rejectCashMovementDelete(context.Background(), "m1"); err == nil {
		t.Fatal("delete must be refused")
	}
	if err := rejectCashMovementCreate(withCashMovementDomainWrite(context.Background()), map[string]any{"amount": 10}); err != nil {
		t.Fatalf("drawer create: %v", err)
	}

	f := newCloseFixture(t, map[string]any{"status": "open"})
	f.repo.Seed("CashMovement", map[string]any{
		"id": "m1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1",
		"movement_type": "drop", "amount": 25.0,
	})
	if _, err := f.svc.CashMovements().Create(f.ctx, map[string]any{
		"register_id": "reg-1", "movement_type": "cash_in", "amount": 40,
	}); err == nil {
		t.Fatal("generic create of a cash movement must be refused")
	}
	if _, err := f.svc.CashMovements().Update(f.ctx, "m1", map[string]any{"amount": 1}); err == nil {
		t.Fatal("generic update of a cash movement must be refused")
	}
	if err := f.svc.CashMovements().Delete(f.ctx, "m1"); err == nil {
		t.Fatal("generic delete of a cash movement must be refused")
	}
	if _, err := f.svc.CashMovements().Archive(f.ctx, "m1"); err == nil {
		t.Fatal("generic archive of a cash movement must be refused")
	}
	row, _ := f.repo.Get(f.ctx, "CashMovement", "m1")
	if row["amount"] != 25.0 || row["movement_type"] != "drop" {
		t.Fatalf("cash movement changed to %#v", row)
	}
}
