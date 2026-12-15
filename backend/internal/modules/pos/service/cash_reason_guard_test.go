package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

func TestCashReasonWritesAreCatalogOnly(t *testing.T) {
	created := map[string]any{"label": " Change Fund ", "reason_type": "CASH_IN"}
	if err := normalizeCashReasonCreate(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	if created["is_active"] != true || created["reason_type"] != "cash_in" || created["label"] != "Change Fund" {
		t.Fatalf("create = %#v", created)
	}
	if err := normalizeCashReasonCreate(context.Background(), map[string]any{
		"label": "Drop", "reason_type": "cash_out", "amount": 10,
	}); err == nil {
		t.Fatal("a reason cannot carry an amount")
	}
	if err := normalizeCashReasonCreate(context.Background(), map[string]any{
		"label": "Drop", "reason_type": "cash_out", "status": "active",
	}); err == nil {
		t.Fatal("a reason has no status")
	}
	if err := normalizeCashReasonUpdate(context.Background(), "r1", map[string]any{"is_active": false}); err != nil {
		t.Fatal(err)
	}
	if err := normalizeCashReasonUpdate(context.Background(), "r1", map[string]any{"reason_type": "suspended"}); err == nil {
		t.Fatal("unknown reason type must be refused")
	}

	f := newCloseFixture(t, map[string]any{"status": "open"})
	if _, err := f.svc.CashTransactionReasons().Create(f.ctx, map[string]any{
		"label": "Paid out", "reason_type": "cash_out", "amount": 5,
	}); err == nil {
		t.Fatal("generic create with an amount must be refused")
	}
	saved, err := f.svc.CashTransactionReasons().Create(f.ctx, map[string]any{
		"label": "Float", "reason_type": "cash_in",
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved["is_active"] != true {
		t.Fatalf("saved = %#v", saved)
	}
	if _, err := f.svc.CashTransactionReasons().Create(f.ctx, map[string]any{
		"label": " float ", "reason_type": "both",
	}); err == nil {
		t.Fatal("a second reason with the same name must be refused")
	}
	if _, err := f.svc.CashTransactionReasons().Update(f.ctx, crud.Stringify(saved["id"]), map[string]any{
		"label": "Float", "description": "renamed nothing",
	}); err != nil {
		t.Fatalf("saving a reason under its own name: %v", err)
	}
}
