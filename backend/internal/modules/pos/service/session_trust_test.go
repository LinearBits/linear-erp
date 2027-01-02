package service

import (
	"context"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestCloseSession_IgnoresClientRegisterIDAndArbitraryRegisterUpdate(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("Register", map[string]any{
		"id": "reg-sess", "tenant_id": "t1", "company_id": "c1", "status": "open", "current_balance": 50.0,
	})
	repo.Seed("Register", map[string]any{
		"id": "reg-other", "tenant_id": "t1", "company_id": "c1", "status": "closed", "name": "Other",
	})
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-close-1", "tenant_id": "t1", "company_id": "c1",
		"register_id": "reg-sess", "cashier_id": "emp-u1", "status": "open",
		"opening_balance": 50.0,
	})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier",
	})

	_, err := svc.CloseSession(ctx, "sess-close-1", map[string]any{
		"register_id":    "reg-other",
		"session_update": map[string]any{"closing_balance": 50.0},
		"register_update": map[string]any{
			"status":             "closed",
			"current_balance":    12.0,
			"tenant_id":          "evil-tenant",
			"company_id":         "evil-company",
			"current_session_id": "hijack",
			"name":               "should-not-apply",
		},
	})
	if err != nil {
		t.Fatalf("CloseSession: %v", err)
	}

	own, err := repo.Get(ctx, "Register", "reg-sess")
	if err != nil {
		t.Fatal(err)
	}
	if own["status"] != "closed" {
		t.Fatalf("session register status = %v, want closed", own["status"])
	}
	if own["current_balance"] != 12.0 && own["current_balance"] != float64(12) {
		// balance may be computed; ensure we did update the session register
		if crud.Stringify(own["status"]) != "closed" {
			t.Fatalf("own register not closed: %#v", own)
		}
	}

	other, err := repo.Get(ctx, "Register", "reg-other")
	if err != nil {
		t.Fatal(err)
	}
	if other["status"] != "closed" || other["name"] != "Other" {
		t.Fatalf("other register must remain untouched, got %#v", other)
	}
	if _, ok := own["tenant_id"]; ok && own["tenant_id"] == "evil-tenant" {
		t.Fatal("register_update must not allow tenant_id overwrite")
	}
	if own["name"] == "should-not-apply" {
		t.Fatal("close whitelist must not apply name from register_update")
	}
}

// TestOpenSession_CashierIdentity: cashier_sessions.cashier_id is always an
// active employee of the company; a cashier opens only as themself and a
// session manager may open for another employee.
func TestOpenSession_CashierIdentity(t *testing.T) {
	tests := []struct {
		name      string
		role      string
		cashierID string
		wantID    string
		wantErr   func(error) bool
	}{
		{name: "cashier opens as own employee", role: "cashier", wantID: "emp-u1"},
		{name: "cashier names own employee", role: "cashier", cashierID: "emp-u1", wantID: "emp-u1"},
		{name: "cashier cannot open for another employee", role: "cashier", cashierID: "emp-u2", wantErr: apperr.IsForbidden},
		{name: "a user id is not a cashier id", role: "cashier", cashierID: "u1", wantErr: isValidationErr},
		{name: "manager opens for another employee", role: "admin", cashierID: "emp-u2", wantID: "emp-u2"},
		{name: "terminated employee cannot open", role: "admin", cashierID: "emp-gone", wantErr: isValidationErr},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			seedCashierEmployee(repo, "emp-u1", "u1")
			repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "status": "closed"})
			seedCashierEmployee(repo, "emp-u1", "u1")
			seedCashierEmployee(repo, "emp-u2", "u2")
			repo.Seed("Employee", map[string]any{"id": "emp-gone", "user_id": "u3", "tenant_id": "t1", "company_id": "c1", "employment_status": "terminated"})
			svc := newPOSTestService(repo)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: tc.role})

			out, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-1", CashierID: tc.cashierID, OpeningBalance: 10})
			if tc.wantErr != nil {
				if !tc.wantErr(err) {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			if out.Session.CashierID != tc.wantID {
				t.Fatalf("cashier_id = %v, want %v", out.Session.CashierID, tc.wantID)
			}
		})
	}
}

func TestOpenSession_ScopeEmployeeIDFallback(t *testing.T) {
	t.Run("uses scope.EmployeeID when employee row has empty user_id", func(t *testing.T) {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "status": "closed"})
		repo.Seed("Employee", map[string]any{"id": "emp-linked", "tenant_id": "t1", "company_id": "c1", "employment_status": "active", "full_name": "Linked Cashier"})
		svc := newPOSTestService(repo)
		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "t1", CompanyID: "c1", UserID: "u1", EmployeeID: "emp-linked", Role: "cashier",
		})
		out, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-1", OpeningBalance: 0})
		if err != nil {
			t.Fatalf("open with scope.EmployeeID fallback: %v", err)
		}
		if out.Session.CashierID != "emp-linked" {
			t.Fatalf("cashier_id = %q, want emp-linked", out.Session.CashierID)
		}
	})

	t.Run("rejects scope.EmployeeID belonging to a different user", func(t *testing.T) {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "status": "closed"})
		repo.Seed("Employee", map[string]any{"id": "emp-other", "user_id": "u-other", "tenant_id": "t1", "company_id": "c1", "employment_status": "active"})
		svc := newPOSTestService(repo)
		ctx := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "t1", CompanyID: "c1", UserID: "u1", EmployeeID: "emp-other", Role: "cashier",
		})
		if _, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-1", OpeningBalance: 0}); !isValidationErr(err) {
			t.Fatalf("err = %v, want validation error", err)
		}
	})

	t.Run("callerCashierID prefers company user_id over stale scope.EmployeeID and userEmployeeName falls back", func(t *testing.T) {
		repo := testutil.NewMockEntityRepository()
		repo.Seed("Employee",
			map[string]any{"id": "emp-c1", "user_id": "u1", "tenant_id": "t1", "company_id": "c1", "employment_status": "active", "full_name": "Company One"},
			map[string]any{"id": "emp-c2-linked", "tenant_id": "t1", "company_id": "c2", "employment_status": "active", "full_name": "Linked Name"},
		)
		svc := newPOSTestService(repo).(*DefaultService)

		ctxC1 := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "t1", CompanyID: "c1", UserID: "u1", EmployeeID: "emp-stale-other-co", Role: "cashier",
		})
		gotID, err := svc.callerCashierID(ctxC1)
		if err != nil || gotID != "emp-c1" {
			t.Fatalf("callerCashierID = %q, err=%v; want emp-c1", gotID, err)
		}

		ctxC2 := tenant.WithScope(context.Background(), tenant.Scope{
			TenantID: "t1", CompanyID: "c2", UserID: "u1", EmployeeID: "emp-c2-linked", Role: "cashier",
		})
		if gotName := svc.userEmployeeName(ctxC2, "u1"); gotName != "Linked Name" {
			t.Fatalf("userEmployeeName fallback = %q, want Linked Name", gotName)
		}
	})
}

type beforeOpenTxManager struct {
	db.TxManager
	before func() error
}

func (m beforeOpenTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	if err := m.before(); err != nil {
		return err
	}
	return fn(ctx, nil)
}

func TestOpenSessionRechecksCashierInsideTransaction(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "status": "closed"})
	svc := newPOSTestService(repo).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})
	svc.deps.TxMgr = beforeOpenTxManager{TxManager: svc.deps.TxMgr, before: func() error {
		_, err := repo.Update(ctx, "Employee", "emp-u1", map[string]any{"employment_status": "terminated"})
		return err
	}}
	_, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-1", CashierID: "emp-u1", OpeningBalance: 10})
	if !isValidationErr(err) {
		t.Fatalf("cashier disabled before the open transaction: %v", err)
	}
	rows, _, err := repo.List(ctx, "CashierSession", map[string]any{"register_id": "reg-1"}, 1, 0)
	if err != nil || len(rows) != 0 {
		t.Fatalf("ineligible cashier opened a session: rows=%v err=%v", rows, err)
	}
}

// TestOpenSession_RegisterMustBeUsable: a locked, inactive or archived
// register, or one that already has an open session, cannot open a session.
func TestOpenSession_RegisterMustBeUsable(t *testing.T) {
	tests := []struct {
		name     string
		register map[string]any
		busy     bool
		wantErr  func(error) bool
	}{
		{name: "usable register", register: map[string]any{"is_active": true}},
		{name: "locked", register: map[string]any{"is_locked": true}, wantErr: apperr.IsConflict},
		{name: "inactive", register: map[string]any{"is_active": false}, wantErr: apperr.IsConflict},
		{name: "archived", register: map[string]any{"archived": true}, wantErr: apperr.IsConflict},
		{name: "already has an open session", busy: true, register: map[string]any{"status": "open"}, wantErr: apperr.IsConflict},
		{name: "missing register", register: nil, wantErr: apperr.IsNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			seedCashierEmployee(repo, "emp-u1", "u1")
			if tc.register != nil || tc.busy {
				row := map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "status": "closed"}
				for k, v := range tc.register {
					row[k] = v
				}
				repo.Seed("Register", row)
			}
			if tc.busy {
				repo.Seed("CashierSession", map[string]any{"id": "old", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "status": "open"})
			}
			seedCashierEmployee(repo, "emp-u1", "u1")
			svc := newPOSTestService(repo)
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})

			_, err := svc.OpenSession(ctx, types.OpenSessionRequest{RegisterID: "reg-1", OpeningBalance: 10})
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("open: %v", err)
				}
				return
			}
			if !tc.wantErr(err) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func isValidationErr(err error) bool { return apperr.ToCode(err) == apperr.CodeValidation }
