package service

import (
	"context"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestAuthorizeSaleSession(t *testing.T) {
	closedAt := time.Date(2026, 9, 1, 18, 0, 0, 0, time.UTC)
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	seedCashierEmployee(repo, "emp-u2", "u2")
	repo.Seed("CashierSession",
		map[string]any{"id": "open-u1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "cashier_id": "emp-u1", "cashier_name": "Una", "status": "open"},
		map[string]any{"id": "open-u2", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-2", "cashier_id": "emp-u2", "status": "open"},
		map[string]any{"id": "open-no-register", "tenant_id": "t1", "company_id": "c1", "cashier_id": "emp-u1", "status": "open"},
		map[string]any{"id": "closed-u1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "cashier_id": "emp-u1", "status": "closed", "closed_at": closedAt},
		map[string]any{"id": "forced-u1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "cashier_id": "emp-u1", "status": "force_closed",
			"opened_at": closedAt.Add(-8 * time.Hour), "closed_at": closedAt},
	)
	svc := newPOSTestService(repo).(*DefaultService)
	cashier := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", EmployeeID: "emp-u1", Role: "cashier"})
	admin := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u9", Role: "tenant_admin"})
	adminAtTill1 := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u9", Role: "tenant_admin", TillRegisterID: "reg-1"})
	before, after := closedAt.Add(-time.Hour), closedAt.Add(time.Hour)

	got, err := svc.AuthorizeSaleSession(cashier, "open-u1", nil)
	if err != nil || got.CashierID != "emp-u1" || got.RegisterID != "reg-1" || got.CashierName != "Una" || got.Late {
		t.Fatalf("own open session: %+v, %v", got, err)
	}
	if _, err := svc.AuthorizeSaleSession(admin, "open-u2", nil); err != nil {
		t.Fatalf("admin on another cashier's session: %v", err)
	}
	if got, err := svc.AuthorizeSaleSession(cashier, "forced-u1", &before); err != nil || !got.Late || !got.OpenedAt.Equal(closedAt.Add(-8*time.Hour)) {
		t.Fatalf("offline sale queued before a force-close: %+v, %v", got, err)
	}
	beforeOpen := closedAt.Add(-9 * time.Hour)
	for name, tc := range map[string]struct {
		ctx      context.Context
		session  string
		queuedAt *time.Time
		want     func(error) bool
	}{
		"another cashier's session":                  {cashier, "open-u2", nil, apperr.IsForbidden},
		"a till rings on another register's session": {adminAtTill1, "open-u2", nil, apperr.IsForbidden},
		"closed session":                             {cashier, "closed-u1", nil, apperr.IsConflict},
		// The terminal closed this session itself after its queue drained:
		// a queued_at on it is an online sale.
		"queued on a session its terminal closed": {cashier, "closed-u1", &before, apperr.IsConflict},
		"queued after the close":                  {cashier, "forced-u1", &after, apperr.IsConflict},
		"queued before the session opened":        {cashier, "forced-u1", &beforeOpen, apperr.IsConflict},
		"unknown session":                         {cashier, "nope", nil, apperr.IsNotFound},
		"no session":                              {cashier, " ", nil, apperr.IsClientStatus},
		"session without register":                {cashier, "open-no-register", nil, apperr.IsClientStatus},
	} {
		if _, err := svc.AuthorizeSaleSession(tc.ctx, tc.session, tc.queuedAt); !tc.want(err) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

// An open session keeps a queue time only inside its open hours and not after
// the request arrived: an online request cannot backdate itself into the
// offline leniency. A force-closed session's late sale keeps its queue time.
func TestAuthorizeSaleSessionValidatesQueuedAt(t *testing.T) {
	now := time.Now().UTC()
	opened := now.Add(-2 * time.Hour)
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("CashierSession",
		map[string]any{"id": "open-u1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "cashier_id": "emp-u1", "status": "open", "opened_at": opened},
		map[string]any{"id": "forced-u1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "cashier_id": "emp-u1", "status": "force_closed",
			"opened_at": opened, "closed_at": now.Add(-time.Minute)},
	)
	svc := newPOSTestService(repo).(*DefaultService)
	cashier := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", EmployeeID: "emp-u1", Role: "cashier"})
	inHours, beforeOpen, future := now.Add(-time.Hour), opened.Add(-time.Hour), now.Add(time.Hour)

	if got, err := svc.AuthorizeSaleSession(cashier, "open-u1", &inHours); err != nil || got.QueuedAt == nil || !got.QueuedAt.Equal(inHours) {
		t.Fatalf("queued during the open session: %+v, %v", got, err)
	}
	for name, at := range map[string]*time.Time{"before the session opened": &beforeOpen, "after the request arrived": &future, "online": nil} {
		if got, err := svc.AuthorizeSaleSession(cashier, "open-u1", at); err != nil || got.QueuedAt != nil || got.Late {
			t.Errorf("%s: %+v, %v; want accepted without a queue time", name, got, err)
		}
	}
	if got, err := svc.AuthorizeSaleSession(cashier, "forced-u1", &inHours); err != nil || !got.Late || got.QueuedAt == nil {
		t.Fatalf("late sale on a force-closed session: %+v, %v", got, err)
	}
	if _, err := svc.AuthorizeSaleSession(cashier, "forced-u1", &future); !apperr.IsConflict(err) {
		t.Fatalf("a queue time after the request arrived took a late sale: %v", err)
	}
}

// A terminal clock a little off the server's keeps the leniency, its queue
// time clamped into the session's hours.
func TestQueuedInOpenSessionToleratesClockSkew(t *testing.T) {
	now := time.Now().UTC()
	opened := now.Add(-time.Hour)
	ahead, behind := now.Add(time.Minute), opened.Add(-time.Minute)
	if got := queuedInOpenSession(opened, &ahead, now); got == nil || !got.Equal(now) {
		t.Fatalf("a minute ahead: %v, want now", got)
	}
	if got := queuedInOpenSession(opened, &behind, now); got == nil || !got.Equal(opened) {
		t.Fatalf("a minute behind the opening: %v, want the opening", got)
	}
}
