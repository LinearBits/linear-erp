package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestOpenSession_ClosedRegisterReopensTheCashiersOwnSession(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("Register", map[string]any{
		"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "status": "closed", "current_balance": 40.0,
	})
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-own", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1",
		"cashier_id": "emp-u1", "status": "open", "opening_balance": 40.0,
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})

	out, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-1", CashierID: "emp-u1", OpeningBalance: 99})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if out.Session.ID != "sess-own" || out.Session.Status != "open" {
		t.Fatalf("session = %+v, want the existing open session", out.Session)
	}
	reg, err := repo.Get(ctx, "Register", "reg-1")
	if err != nil {
		t.Fatal(err)
	}
	if reg["status"] != "open" {
		t.Fatalf("register status = %v, want open", reg["status"])
	}
	if asFloat(reg["current_balance"]) != 40 {
		t.Fatalf("register balance = %v, want the existing drawer 40", reg["current_balance"])
	}
	rows, _, err := repo.List(ctx, "CashierSession", map[string]any{"register_id": "reg-1"}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("sessions = %d, want the original session only", len(rows))
	}
}

func TestOpenSession_OwnOpenShiftIsIdempotent(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("Register", map[string]any{
		"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "status": "open", "current_balance": 40.0,
	})
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-own", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1",
		"cashier_id": "emp-u1", "status": "open", "opening_balance": 40.0,
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})

	out, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-1", CashierID: "emp-u1", OpeningBalance: 99})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if out.Session.ID != "sess-own" {
		t.Fatalf("session = %s, want the existing shift", out.Session.ID)
	}
	rows, _, err := repo.List(ctx, "CashierSession", map[string]any{"register_id": "reg-1"}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("sessions = %d, want one", len(rows))
	}
	reg, err := repo.Get(ctx, "Register", "reg-1")
	if err != nil {
		t.Fatal(err)
	}
	if reg["status"] != "open" || asFloat(reg["current_balance"]) != 40 {
		t.Fatalf("register = %v / %v, want open at 40", reg["status"], reg["current_balance"])
	}
}

func TestOpenSession_LockedRegisterKeepsLeftoverSession(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	seedCashierEmployee(repo, "emp-u2", "u2")
	repo.Seed("Register", map[string]any{
		"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "status": "closed", "is_locked": true,
	})
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-other", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1",
		"cashier_id": "emp-u2", "status": "open", "opening_balance": 25.0,
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})

	_, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-1", CashierID: "emp-u1", OpeningBalance: 10})
	if !apperr.IsConflict(err) {
		t.Fatalf("open = %v, want conflict", err)
	}
	old, err := repo.Get(ctx, "CashierSession", "sess-other")
	if err != nil {
		t.Fatal(err)
	}
	if old["status"] != "open" {
		t.Fatalf("leftover status = %v, want open", old["status"])
	}
}

func TestOpenSession_ClosedRegisterRetiresLeftoverSession(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	seedCashierEmployee(repo, "emp-u2", "u2")
	repo.Seed("Register", map[string]any{
		"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "status": "closed", "current_balance": 25.0,
	})
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-other", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1",
		"cashier_id": "emp-u2", "cashier_name": "Alaa Employee", "status": "open", "opening_balance": 25.0,
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})

	out, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-1", CashierID: "emp-u1", OpeningBalance: 10})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if out.Session.ID == "sess-other" || out.Session.ID == "" || out.Session.CashierID != "emp-u1" || out.Session.Status != "open" {
		t.Fatalf("session = %+v, want a new session for emp-u1", out.Session)
	}
	old, err := repo.Get(ctx, "CashierSession", "sess-other")
	if err != nil {
		t.Fatal(err)
	}
	if old["status"] != "force_closed" || old["close_reason"] != "register_shift_closed" {
		t.Fatalf("leftover session = %v / %v, want force_closed / register_shift_closed", old["status"], old["close_reason"])
	}
	reg, err := repo.Get(ctx, "Register", "reg-1")
	if err != nil {
		t.Fatal(err)
	}
	if reg["status"] != "open" || asFloat(reg["current_balance"]) != 10 {
		t.Fatalf("register = %v / %v, want open at the new opening float", reg["status"], reg["current_balance"])
	}
}
