package service

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestDefaultService_IncrementSessionTotals(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "status": "open",
	})
	deps := POSTestDeps(crud.NewCRUDPort(repo))
	deps.TxMgr = testutil.NoOpTxManager{}
	svc := NewService(deps, testPOSRepo(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})

	if err := svc.IncrementSessionTotals(ctx, "t1", "c1", "sess-1", 50, 1, 50, 0, 0); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultService_AdjustSessionTotalsForVoid(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "status": "open",
	})
	deps := POSTestDeps(crud.NewCRUDPort(repo))
	deps.TxMgr = testutil.NoOpTxManager{}
	svc := NewService(deps, testPOSRepo(repo))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})

	if err := svc.AdjustSessionTotalsForVoid(ctx, "t1", "c1", "sess-1", 25, 25, 0, 0); err != nil {
		t.Fatal(err)
	}
}

// TestSessionTotals_OnlyOpenSessions pins items 101/102 and the sale-side
// guard: a closed session's totals are never rewritten, and a void leaves
// total_refunds alone.
func TestSessionTotals_OnlyOpenSessions(t *testing.T) {
	cases := []struct {
		name    string
		status  string
		void    bool
		wantErr bool
	}{
		{"sale on open session", "open", false, false},
		{"sale on closed session", "closed", false, true},
		{"void on open session", "open", true, false},
		{"void on closed session", "closed", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("CashierSession", map[string]any{
				"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "status": tc.status,
				"total_sales": 100.0, "total_cash": 60.0, "total_card": 40.0, "total_transactions": 2,
			})
			svc := newPOSTestService(repo)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})
			var err error
			if tc.void {
				err = svc.AdjustSessionTotalsForVoid(ctx, "t1", "c1", "sess-1", 40, 0, -40, 0)
			} else {
				err = svc.IncrementSessionTotals(ctx, "t1", "c1", "sess-1", 10, 1, 10, 0, 0)
			}
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tc.wantErr)
			}
			if tc.wantErr {
				var ae *apperr.AppError
				if !errors.As(err, &ae) || !apperr.IsConflict(err) {
					t.Fatalf("want conflict, got %v", err)
				}
				wantReason := "session_not_open"
				if tc.void {
					wantReason = "session_closed"
				}
				if d, _ := ae.Details.(map[string]any); d["reason"] != wantReason {
					t.Fatalf("details = %v, want reason %q", ae.Details, wantReason)
				}
			}
			stored, _ := repo.Get(ctx, "CashierSession", "sess-1")
			switch {
			case tc.wantErr:
				if conv.ToFloat64(stored["total_sales"]) != 100 {
					t.Fatalf("closed session rewritten: %v", stored)
				}
			case tc.void:
				if conv.ToFloat64(stored["total_sales"]) != 60 || conv.ToFloat64(stored["total_card"]) != 0 || conv.ToFloat64(stored["total_refunds"]) != 0 {
					t.Fatalf("void totals = %v", stored)
				}
			}
		})
	}
}

// A void after a large drop must take the full cash reverse off the register,
// even when that leaves the book balance negative. Flooring at zero made the
// close report a false overage. Sequence: open 100, cash sale 50, drop 140, void.
func TestAdjustSessionTotalsForVoid_DoesNotFloorRegisterCash(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{
		"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "current_balance": 100.0,
	})
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1",
		"status": "open", "opening_balance": 100.0,
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})
	if err := svc.IncrementSessionTotals(ctx, "t1", "c1", "sess-1", 50, 1, 50, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := testPOSRepo(repo).IncrementRegisterBalance(ctx, "t1", "c1", "reg-1", -140); err != nil {
		t.Fatal(err)
	}
	if err := svc.AdjustSessionTotalsForVoid(ctx, "t1", "c1", "sess-1", 50, -50, 0, 0); err != nil {
		t.Fatal(err)
	}
	reg, _ := repo.Get(ctx, "Register", "reg-1")
	if got := conv.ToFloat64(reg["current_balance"]); got != -40 {
		t.Fatalf("register balance = %v, want -40", got)
	}
	sess, _ := repo.Get(ctx, "CashierSession", "sess-1")
	if got := conv.ToFloat64(sess["total_cash"]); got != 0 {
		t.Fatalf("session cash = %v, want 0", got)
	}
}

func TestIncrementSessionTotals_MobileDoesNotCountAsCard(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "status": "open",
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})
	if err := svc.IncrementSessionTotals(ctx, "t1", "c1", "sess-1", 40, 1, 0, 0, 40); err != nil {
		t.Fatal(err)
	}
	sess, _ := repo.Get(ctx, "CashierSession", "sess-1")
	if conv.ToFloat64(sess["total_mobile"]) != 40 || conv.ToFloat64(sess["total_card"]) != 0 {
		t.Fatalf("mobile/card = %v/%v, want 40/0", sess["total_mobile"], sess["total_card"])
	}
}

func TestAdjustSessionTotalsForVoid_MissingSessionIsNotFound(t *testing.T) {
	svc := newPOSTestService(testutil.NewMockEntityRepository())
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})
	err := svc.AdjustSessionTotalsForVoid(ctx, "t1", "c1", "missing", 10, 0, 0, 0)
	if !apperr.IsNotFound(err) {
		t.Fatalf("err = %v, want NotFound", err)
	}
}
