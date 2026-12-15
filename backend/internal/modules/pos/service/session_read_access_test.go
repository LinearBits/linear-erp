package service

import (
	"context"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TestSessionRead_SupervisorReadsAnySessionOfTheCompany: a supervisor
// (pos:approve) reads any session of their company, its record and its live
// summary, as the back office's session views need; another cashier still may
// not, another company's session stays out of reach, and reading is not
// managing: the supervisor still cannot close someone else's till.
func TestSessionRead_SupervisorReadsAnySessionOfTheCompany(t *testing.T) {
	f := newCloseFixture(t, map[string]any{"opening_balance": 100.0})
	f.repo.Seed("CashierSession", map[string]any{
		"id": "sess-c2", "tenant_id": "t1", "company_id": "c2", "register_id": "reg-9",
		"cashier_id": "emp-u1", "status": "open",
	})
	as := func(userID, role string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: userID, Role: role})
	}
	supervisor := as("sup-1", "supervisor")

	if _, err := f.svc.GetSessionSummaryFromPayload(supervisor, "sess-1"); err != nil {
		t.Fatalf("supervisor reading the summary: %v", err)
	}
	if _, err := f.svc.GetSessionFromPayload(supervisor, "sess-1"); err != nil {
		t.Fatalf("supervisor reading the session: %v", err)
	}
	if _, err := f.svc.GetSessionSummaryFromPayload(as("u2", "cashier"), "sess-1"); !apperr.IsForbidden(err) {
		t.Fatalf("another cashier reading the summary = %v, want forbidden", err)
	}
	if _, err := f.svc.GetSessionSummaryFromPayload(supervisor, "sess-c2"); err == nil {
		t.Fatal("supervisor read another company's session")
	}
	if _, err := f.svc.CloseSession(supervisor, "sess-1", map[string]any{"session_update": map[string]any{"closing_balance": 100.0}}); !apperr.IsForbidden(err) {
		t.Fatalf("supervisor closing someone else's till = %v, want forbidden", err)
	}
}
