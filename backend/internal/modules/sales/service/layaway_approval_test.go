package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// layawayRule sends goods over 500 to a manager, goods over 1000 to the
// company's own role for it, and lets smaller ones go. It says nothing about a
// supervisor who sets 700 aside.
func layawayRule(in map[string]any) map[string]any {
	amount := in["amount"].(float64)
	switch {
	case in["entity_type"] != recordLayaway || in["requester_role"] == "supervisor" && amount == 700:
		return nil
	case amount > 1000:
		return map[string]any{"auto_approve": false, "primary_approver_role": "Head of stores"}
	case amount > 500:
		return map[string]any{"auto_approve": false, "primary_approver_role": "manager"}
	}
	return map[string]any{"auto_approve": true, "primary_approver_role": ""}
}

func layawayRuleFixture(t *testing.T) (*DefaultService, *publishedRules) {
	t.Helper()
	svc, repo, _ := salesOrderApprovalFixture(t)
	repo.Seed("Role", map[string]any{"id": "role-7", "tenant_id": "t1", "company_id": "c1", "name": "Head of stores", "base_role_type": "supervisor", "is_active": true, "is_system_role": false})
	rules := publish(t, "company", map[string]func(map[string]any) map[string]any{route.ApprovalRouteLogicKey: layawayRule})
	rules.texts = map[string][]string{route.ApprovalRouteLogicKey: {recordLayaway, "manager", "Head of stores"}}
	return svc, rules
}

func TestLayaway_WhoSetsGoodsAsideByTheApprovalRule(t *testing.T) {
	svc, rules := layawayRuleFixture(t)
	atTill := func(tier string, person ...tenant.RoleGrant) tenant.Scope {
		return tenant.Scope{Role: tier}.Behind(person)
	}
	for _, tc := range []struct {
		name   string
		scope  tenant.Scope
		amount float64
		want   string
	}{
		{name: "a cashier, little", scope: tenant.Scope{Role: "cashier"}, amount: 100},
		{name: "a cashier, much", scope: tenant.Scope{Role: "cashier"}, amount: 501, want: "may set aside goods worth EGP 501.00: manager."},
		{name: "a supervisor, much", scope: tenant.Scope{Role: "supervisor"}, amount: 501, want: ": manager."},
		{name: "a manager", scope: tenant.Scope{Role: "manager"}, amount: 501},
		{name: "a role based on manager", scope: tenant.Scope{Role: "shop_lead", BaseRoleType: "manager", RoleID: "role-1"}, amount: 501},
		{name: "the administrator", scope: tenant.Scope{Role: "company_admin"}, amount: 1001},
		{name: "a till signed in by a cashier", scope: atTill("pos_cashier", tenant.RoleGrant{Role: "cashier"}), amount: 501, want: ": manager."},
		{name: "a till signed in by a manager", scope: atTill("pos_supervisor", tenant.RoleGrant{Role: "manager"}), amount: 501},
		{name: "a till signed in by the administrator", scope: atTill("pos_admin"), amount: 1001},
		{name: "the company's own role", scope: tenant.Scope{Role: "head_of_stores", BaseRoleType: "supervisor", RoleID: "role-7"}, amount: 1001},
		{name: "somebody above it", scope: tenant.Scope{Role: "manager"}, amount: 1001},
		{name: "the role it is based on", scope: tenant.Scope{Role: "supervisor"}, amount: 1001, want: ": Head of stores."},
		{name: "no row speaks for it", scope: tenant.Scope{Role: "supervisor"}, amount: 700},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.scope.TenantID, tc.scope.CompanyID, tc.scope.UserID = "t1", "c1", "u1"
			err := svc.refuseUnapprovedLayaway(tenant.WithScope(context.Background(), tc.scope), "EGP", tc.amount, 2)
			if tc.want == "" && err != nil {
				t.Fatal(err)
			}
			if tc.want != "" {
				wantRefusal(t, err, tc.want)
				wantRule(t, err, route.ApprovalRouteLogicKey)
			}
		})
	}
	if role := rules.asked[route.ApprovalRouteLogicKey][6]["requester_role"]; role != "cashier" {
		t.Fatalf("a cashier's till asks as %q", role)
	}
}

func TestLayaway_ARoleThatCannotDecideLeavesItToTheUsualApprovers(t *testing.T) {
	svc, rules := layawayRuleFixture(t)
	rules.rules[route.ApprovalRouteLogicKey] = func(map[string]any) map[string]any {
		return map[string]any{"auto_approve": false, "primary_approver_role": "cashier"}
	}
	ask := func(role string) error {
		return svc.refuseUnapprovedLayaway(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: role}), "EGP", 100, 2)
	}
	wantRefusal(t, ask("cashier"), "supervisor, company admin")
	if err := ask("supervisor"); err != nil {
		t.Fatal(err)
	}
}

// The row at the end of a rule that is meant for everything else was written
// when goods set aside did not ask it.
func TestLayaway_IsNotHeldByARuleThatDoesNotNameIt(t *testing.T) {
	svc, rules := layawayRuleFixture(t)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "cashier"})
	rules.texts[route.ApprovalRouteLogicKey] = []string{"purchase_order"}
	if err := svc.refuseUnapprovedLayaway(ctx, "EGP", 5000, 2); err != nil {
		t.Fatal(err)
	}
	rules.texts[route.ApprovalRouteLogicKey], rules.source = []string{recordLayaway}, "platform"
	if err := svc.refuseUnapprovedLayaway(ctx, "EGP", 5000, 2); err != nil {
		t.Fatal(err)
	}
	if n := len(rules.asked[route.ApprovalRouteLogicKey]); n != 0 {
		t.Fatalf("the rule was asked %d times: %s", n, strings.Join(rules.texts[route.ApprovalRouteLogicKey], ", "))
	}
}
