package service

import (
	"context"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The open session of a cashier who has left takes no more sales, returns or
// drawer movements, from anyone; a manager closes it. Once force-closed, the
// offline sales its terminal queued while it was open still land as late.
func TestLeaverCashierSessionTakesNoMoreWork(t *testing.T) {
	closedAt := time.Now().UTC().Add(-time.Hour)
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	for id, status := range map[string]string{"emp-term": "terminated", "emp-res": "resigned", "emp-leave": "on_leave"} {
		repo.Seed("Employee", map[string]any{"id": id, "tenant_id": "t1", "company_id": "c1", "employment_status": status})
	}
	repo.Seed("CashierSession",
		map[string]any{"id": "open-u1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "cashier_id": "emp-u1", "status": "open"},
		map[string]any{"id": "open-term", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "cashier_id": "emp-term", "status": "open"},
		map[string]any{"id": "open-res", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "cashier_id": "emp-res", "status": "open"},
		map[string]any{"id": "open-gone", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "cashier_id": "emp-deleted", "status": "open"},
		map[string]any{"id": "open-leave", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "cashier_id": "emp-leave", "status": "open"},
		map[string]any{"id": "forced-term", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "cashier_id": "emp-term", "status": "force_closed",
			"opened_at": closedAt.Add(-8 * time.Hour), "closed_at": closedAt},
	)
	svc := newPOSTestService(repo).(*DefaultService)
	admin := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u9", Role: "tenant_admin"})

	for _, session := range []string{"open-term", "open-res", "open-gone"} {
		_, err := svc.AuthorizeSaleSession(admin, session, nil)
		if !apperr.IsConflict(err) {
			t.Errorf("sale on %s: err = %v, want conflict", session, err)
		}
		if _, _, err := svc.cashMovementCashier(admin, session, "reg-1", true); !apperr.IsConflict(err) {
			t.Errorf("drawer movement on %s: err = %v, want conflict", session, err)
		}
	}
	for _, session := range []string{"open-u1", "open-leave"} {
		if _, err := svc.AuthorizeSaleSession(admin, session, nil); err != nil {
			t.Errorf("sale on %s: %v", session, err)
		}
	}
	queued := closedAt.Add(-time.Hour)
	if got, err := svc.AuthorizeSaleSession(admin, "forced-term", &queued); err != nil || !got.Late {
		t.Fatalf("offline sale queued before the force-close: %+v, %v", got, err)
	}
}

// A leaver may not open a till session for themself or be opened one.
func TestResignedEmployeeCannotWorkATill(t *testing.T) {
	if employeeActiveForPOSLogin("resigned") || employeeActiveForPOSLogin(" Terminated ") {
		t.Fatal("a leaver is offered the till")
	}
	if !employeeActiveForPOSLogin("active") || !employeeActiveForPOSLogin("") {
		t.Fatal("a working employee is refused the till")
	}
}
