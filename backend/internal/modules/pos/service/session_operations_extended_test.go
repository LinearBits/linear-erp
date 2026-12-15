package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestUpdateSessionFromPayload(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-upd", "tenant_id": "t1", "company_id": "c1",
		"register_id": "reg-1", "cashier_id": "emp-u1", "status": "open",
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})
	out, err := svc.UpdateSessionFromPayload(ctx, "sess-upd", map[string]any{"notes": "shift note"})
	if err != nil {
		t.Fatal(err)
	}
	payload, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("expected map, got %T", out)
	}
	if payload["session"] == nil {
		t.Fatalf("out=%v", payload)
	}
}

func TestHeartbeatSessionFromPayload(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-hb2", "tenant_id": "t1", "company_id": "c1",
		"register_id": "reg-1", "cashier_id": "emp-u1", "status": "open",
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})
	if _, err := svc.HeartbeatSessionFromPayload(ctx, "sess-hb2"); err != nil {
		t.Fatal(err)
	}
}
