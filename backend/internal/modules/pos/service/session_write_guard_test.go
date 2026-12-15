package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericCashierSessionWritesAreGuarded(t *testing.T) {
	if err := NormalizeCashierSessionCreate(context.Background(), map[string]any{
		"register_id": "reg-1", "status": "closed",
	}); err == nil {
		t.Fatal("generic create must be refused")
	}
	if err := NormalizeCashierSessionUpdate(context.Background(), map[string]any{"status": "closed", "total_sales": 10}); err == nil {
		t.Fatal("generic update must be refused")
	}
	if err := rejectCashierSessionDelete(context.Background(), "sess-1"); err == nil {
		t.Fatal("generic delete must be refused")
	}
	existing := map[string]any{"status": "open"}
	if err := entitypolicy.CheckGenericStatusChange("cashiersession", existing, map[string]any{"status": "closed"}); err == nil {
		t.Fatal("generic status change must be refused")
	}

	domain := withSessionDomainWrite(context.Background())
	opened := map[string]any{"register_id": "reg-1", "status": "open"}
	if err := NormalizeCashierSessionCreate(domain, opened); err != nil {
		t.Fatalf("open create: %v", err)
	}
	if opened["status"] != "open" {
		t.Fatalf("status = %v", opened["status"])
	}
	if err := NormalizeCashierSessionCreate(domain, map[string]any{"register_id": "reg-1", "status": "closed"}); err == nil {
		t.Fatal("a session cannot be created closed")
	}
	if err := NormalizeCashierSessionUpdate(domain, map[string]any{"status": "closed", "closing_balance": 10}); err != nil {
		t.Fatalf("close update: %v", err)
	}

	f := newCloseFixture(t, map[string]any{"status": "open", "total_sales": 20.0})
	if _, err := f.svc.Update(f.ctx, "sess-1", map[string]any{"status": "closed", "total_sales": 1}); err == nil {
		t.Fatal("generic service update must be refused")
	}
	if err := f.svc.Delete(f.ctx, "sess-1"); err == nil {
		t.Fatal("generic service delete must be refused")
	}
	stored, _ := f.repo.Get(f.ctx, "CashierSession", "sess-1")
	if stored["status"] != "open" || stored["total_sales"] != 20.0 {
		t.Fatalf("session changed to %#v", stored)
	}
}
