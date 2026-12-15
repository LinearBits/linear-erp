package service

import (
	"context"
	"testing"
)

func TestGenericCashierLedgerWritesAreGuarded(t *testing.T) {
	if err := rejectCashierLedgerCreate(context.Background(), map[string]any{"amount": 10}); err == nil {
		t.Fatal("create must be refused")
	}
	if err := rejectCashierLedgerUpdate(context.Background(), "cl1", map[string]any{"amount": 1}); err == nil {
		t.Fatal("update must be refused")
	}
	if err := rejectCashierLedgerDelete(context.Background(), "cl1"); err == nil {
		t.Fatal("delete must be refused")
	}

	f := newCloseFixture(t, map[string]any{"status": "open"})
	f.repo.Seed("CashierLedger", map[string]any{
		"id": "cl1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1",
		"amount": 40.0, "balance_after": 40.0,
	})
	if _, err := f.svc.CashierLedgers().Create(f.ctx, map[string]any{"amount": 10, "session_id": "sess-1"}); err == nil {
		t.Fatal("generic create of a ledger line must be refused")
	}
	if _, err := f.svc.CashierLedgers().Update(f.ctx, "cl1", map[string]any{"amount": 1, "balance_after": 1}); err == nil {
		t.Fatal("generic update of a ledger line must be refused")
	}
	if err := f.svc.CashierLedgers().Delete(f.ctx, "cl1"); err == nil {
		t.Fatal("generic delete of a ledger line must be refused")
	}
	if _, err := f.svc.CashierLedgers().Archive(f.ctx, "cl1"); err == nil {
		t.Fatal("generic archive of a ledger line must be refused")
	}
	row, _ := f.repo.Get(f.ctx, "CashierLedger", "cl1")
	if row["amount"] != 40.0 || row["balance_after"] != 40.0 {
		t.Fatalf("ledger line changed to %#v", row)
	}
}
