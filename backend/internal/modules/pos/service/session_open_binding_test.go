package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func twoRegisters(repo *testutil.MockEntityRepository) {
	for _, id := range []string{"reg-1", "reg-2"} {
		repo.Seed("Register", map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "status": "closed", "current_balance": 0.0, "name": id})
	}
}

// A till signed in on reg-1 cannot open a shift on reg-2.
func TestOpenSession_TillStaysOnItsRegister(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	twoRegisters(repo)
	svc := newPOSTestService(repo).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin", TillRegisterID: "reg-1"})

	_, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-2", CashierID: "emp-u1"})
	if !apperr.IsForbidden(err) {
		t.Fatalf("open on another register: err = %v, want forbidden", err)
	}
	if _, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-1", CashierID: "emp-u1"}); err != nil {
		t.Fatalf("open on the till's own register: %v", err)
	}
}

// One cashier holds one open session: a second till waits for the first to close.
func TestOpenSession_OneOpenSessionPerCashier(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	twoRegisters(repo)
	svc := newPOSTestService(repo).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"})

	first, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-1", CashierID: "emp-u1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-2", CashierID: "emp-u1"}); !apperr.IsConflict(err) {
		t.Fatalf("second open session elsewhere: err = %v, want conflict", err)
	}
	again, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-1", CashierID: "emp-u1"})
	if err != nil || again.Session.ID != first.Session.ID {
		t.Fatalf("re-opening on the same register = %+v, %v; want the same session", again, err)
	}
}
