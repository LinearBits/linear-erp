package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// roleByUserAuthz authorizes an approver with the real RBAC grants of the
// role the test assigns to that user.
type roleByUserAuthz struct {
	plugincaps.AuthorizationPort
	roles map[string]string
}

func (a roleByUserAuthz) Authorize(ctx context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	role, ok := a.roles[req.UserID]
	if !ok {
		return plugincaps.AuthorizeResult{}
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: req.TenantID, CompanyID: req.CompanyID, UserID: req.UserID, Role: role, BaseRoleType: role})
	return a.AuthorizationPort.Authorize(ctx, req)
}

// Supervisors approve return-window overrides (pos:approve), as they approve
// voids and session exceptions; a cashier's approval is refused.
func TestReturnWindowOverride_ApproverRoles(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-old", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().AddDate(0, 0, -75).UTC().Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0, "line_total": 10.0}},
	})
	crudPort := crud.NewCRUDPort(repo)
	e := NewReturnEngine(pluginkit.SalesPolicyFromRegistry(pluginkit.NewServiceRegistry()), crudSalesLookup{repo: crudPort}, roleByUserAuthz{authztest.RealAuthorizationPort(), map[string]string{
		"sup-1": "supervisor", "mgr-1": "manager", "cash-1": "cashier",
	}})
	ctx := tenant.WithScope(context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin", BaseRoleType: "tenant_admin"})

	for approver, want := range map[string]bool{"sup-1": true, "mgr-1": true, "cash-1": false} {
		tok, err := approval.Issue(approver, "t1", "c1",
			approval.Binding{Action: approval.ActionReturnWindowOverride, ResourceID: "sale-old"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		out, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
			SaleID: "sale-old", ApprovalToken: tok, Reason: "late",
			Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if out.Valid != want {
			t.Fatalf("%s approval: valid=%v want %v (%s)", approver, out.Valid, want, out.Reason)
		}
		if want && out.WindowOverriddenBy != approver {
			t.Fatalf("override recorded as %q, want %q", out.WindowOverriddenBy, approver)
		}
	}
}

// agePolicy is published return-policy logic that allows a return within
// window days of the sale, except for the reason it bans outright.
type agePolicy struct {
	plugincaps.SalesPolicyPort
	window int
	banned string
	own    bool
}

func (p agePolicy) EvaluateReturnPolicy(_ context.Context, saleAgeDays int, reason string, _ int, _ float64) plugincaps.ReturnPolicyResult {
	switch {
	case p.banned != "" && reason == p.banned:
		return plugincaps.ReturnPolicyResult{UsedLogic: true, RejectionReason: "Not returnable"}
	case saleAgeDays > p.window:
		return plugincaps.ReturnPolicyResult{UsedLogic: true, Own: p.own, RejectionReason: "Come back within a month."}
	}
	return plugincaps.ReturnPolicyResult{UsedLogic: true, Allowed: true}
}

// A published return-policy rule that refuses a sale for its age is a window
// refusal a supervisor overrides, as without a rule; a refusal for another
// cause stays refused whatever approval comes with it.
func TestReturnWindowOverride_AppliesToAPublishedRule(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-old", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().AddDate(0, 0, -75).UTC().Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0, "line_total": 10.0}},
	})
	crudPort := crud.NewCRUDPort(repo)
	e := NewReturnEngine(agePolicy{window: possettings.Defaults.ReturnWindowDays, banned: "wrong_item"}, crudSalesLookup{repo: crudPort},
		roleByUserAuthz{authztest.RealAuthorizationPort(), map[string]string{"sup-1": "supervisor"}})
	ctx := tenant.WithScope(context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin", BaseRoleType: "tenant_admin"})
	token := func() string {
		tok, err := approval.Issue("sup-1", "t1", "c1",
			approval.Binding{Action: approval.ActionReturnWindowOverride, ResourceID: "sale-old"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	validate := func(tok, reason string) *plugincaps.ValidateReturnResponse {
		t.Helper()
		out, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
			SaleID: "sale-old", ApprovalToken: tok, Reason: reason,
			Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := validate("", "late"); out.Valid || out.ReasonCode != plugincaps.ReturnRefusalWindowExpired {
		t.Fatalf("no approval: valid=%v code=%q, want a window refusal", out.Valid, out.ReasonCode)
	}
	if out := validate(token(), "late"); !out.Valid || out.WindowOverriddenBy != "sup-1" {
		t.Fatalf("supervisor approval: valid=%v by=%q (%s)", out.Valid, out.WindowOverriddenBy, out.Reason)
	}
	if out := validate(token(), "wrong_item"); out.Valid || out.ReasonCode != plugincaps.ReturnRefusalPolicy {
		t.Fatalf("banned reason: valid=%v code=%q, want a policy refusal", out.Valid, out.ReasonCode)
	}
}

// A rule of the company's own says in its own words why the goods come too
// late. The platform's rule goes by the window in Settings, so that is named.
func TestReturnWindowRefusal_TellsTheReasonOfTheCompanysRule(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-old", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().AddDate(0, 0, -75).UTC().Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0, "line_total": 10.0}},
	})
	ctx := tenant.WithScope(context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin", BaseRoleType: "tenant_admin"})
	const needs = "; override not applied: a manager or supervisor approval is required to override the return window"
	for own, want := range map[bool]string{true: "Come back within a month", false: "return window of 60 days has expired"} {
		e := NewReturnEngine(agePolicy{window: possettings.Defaults.ReturnWindowDays, own: own}, crudSalesLookup{repo: crud.NewCRUDPort(repo)},
			roleByUserAuthz{authztest.RealAuthorizationPort(), nil})
		out, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
			SaleID: "sale-old", Reason: "late", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if out.Valid || out.ReasonCode != plugincaps.ReturnRefusalWindowExpired || out.Reason != want+needs {
			t.Fatalf("own %v: valid=%v code=%q %q, want %q", own, out.Valid, out.ReasonCode, out.Reason, want+needs)
		}
	}
}
