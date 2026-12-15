package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// realCashierSessionColumns mirrors cashier_sessions (backend/db/migrations).
// MockEntityRepository does not enforce this, so a close sending a key that is
// not a column would pass against the mock while failing against Postgres.
var realCashierSessionColumns = map[string]bool{
	"id": true, "company_id": true, "tenant_id": true, "register_id": true,
	"cashier_id": true, "status": true, "opened_at": true, "closed_at": true,
	"raw_payload": true, "created_at": true, "updated_at": true, "deleted_at": true,
	"created_by_id": true, "created_by": true, "is_sample": true, "session_number": true,
	"total_cash": true, "register_name": true, "notes": true, "total_card": true,
	"cashier_name": true, "tags": true, "expected_balance": true, "variance": true,
	"closing_balance": true, "total_transactions": true, "opening_balance": true,
	"total_sales": true, "total_refunds": true, "version": true, "last_heartbeat": true,
	"close_reason": true, "closed_by": true, "closed_by_name": true, "cash_in": true,
	"cash_out": true, "total_mobile": true, "total_other": true, "device_id": true,
	"denomination_breakdown": true,
}

type cashierSessionColumnCheckingCRUD struct {
	plugincaps.CRUDPort
	t    *testing.T
	repo *testutil.MockEntityRepository
}

func (c cashierSessionColumnCheckingCRUD) Update(
	ctx context.Context, entity string, id string, payload map[string]any,
) (map[string]any, error) {
	if entity == "CashierSession" {
		for k := range payload {
			if !realCashierSessionColumns[k] {
				c.t.Fatalf("CashierSession update payload has key %q, which is not a real database column", k)
			}
		}
	}
	return c.CRUDPort.Update(ctx, entity, id, payload)
}

// Repair 143: closing a cashier session must be able to persist status,
// closed_at, and variance against real Postgres columns.
func TestCloseSession_UsesRealColumns(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("CashierSession", map[string]any{"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "status": "open"})
	checked := cashierSessionColumnCheckingCRUD{CRUDPort: crud.NewCRUDPort(repo), t: t, repo: repo}
	svc := NewService(POSTestDeps(checked), testPOSRepo(repo))

	out, err := svc.CloseSession(ctx, "sess-1", map[string]any{})
	if err != nil {
		t.Fatalf("CloseSession: %v", err)
	}
	session, _ := out.(map[string]any)["session"].(map[string]any)
	if session["status"] != "closed" || session["closed_at"] == nil {
		t.Fatalf("expected a closed session with closed_at; got %v", session)
	}
}
