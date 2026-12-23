package authcore

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The scopes keys were made with before single areas existed. What each opens
// must not move when an area is added.
func TestEarlierAPIScopesOpenWhatTheyAlwaysDid(t *testing.T) {
	inventory := []string{"product", "productvariant", "stocklevel", "stockmovement", "purchaseorder"}
	sales := []string{"sale", "salesorder", "customer", "return"}
	finance := []string{"invoice", "payment"}
	want := map[string]map[Action][]string{
		"read:inventory":  {ActionView: inventory},
		"write:inventory": {ActionCreate: {"product", "productvariant", "purchaseorder"}, ActionEdit: {"product", "productvariant"}},
		"read:sales":      {ActionView: sales},
		"write:sales":     {ActionCreate: {"sale", "salesorder", "customer"}, ActionEdit: {"customer"}},
		"read:finance":    {ActionView: finance},
		"write:finance":   {ActionCreate: finance},
		"read:reports":    {ActionView: {"report"}},
	}
	resources := map[string]bool{"user": true, "role": true, "payrollrun": true, "expense": true}
	for r := range apiKeyRole().Permissions {
		resources[r] = true
	}
	for scope, opens := range want {
		allowed := map[string]bool{}
		for action, on := range opens {
			for _, r := range on {
				allowed[r+":"+string(action)] = true
			}
		}
		for r := range resources {
			for _, action := range []Action{ActionView, ActionCreate, ActionEdit, ActionDelete, ActionApprove, ActionReceive, ActionManage, "export"} {
				if got := CheckAPIScopePermission([]string{scope}, r, action); got != allowed[r+":"+string(action)] {
					t.Errorf("%s on %s:%s = %v", scope, r, action, got)
				}
			}
		}
	}
}

func TestAPIKeyAreaScopesOpenOnlyTheirArea(t *testing.T) {
	cases := []struct {
		scope, resource string
		action          Action
		want            bool
	}{
		{"read:vendor", "vendor", ActionView, true},
		{"read:vendor", "vendor", ActionEdit, false},
		{"read:vendor", "vendorcontracts", ActionView, false},
		{"write:vendor", "vendor", ActionCreate, true},
		{"write:vendor", "vendor", ActionEdit, true},
		{"write:vendor", "vendor", ActionView, false},
		{"write:vendor", "vendor", ActionDelete, false},
		{"write:quotation", "quotation", ActionCreate, true},
		{"write:quotation", "quotation", ActionEdit, false},
		{"read:account", "account", ActionView, true},
		{"write:account", "account", ActionEdit, false},
		{"write:journalentry", "journalentry", ActionCreate, false},
		{"write:goodsreceipt", "purchaseorder", ActionReceive, true},
		{"write:goodsreceipt", "purchaseorder", ActionCreate, false},
		{"write:purchaseorder", "purchaseorder", ActionReceive, false},
		{"write:purchaseorder", "purchaseorder", ActionApprove, false},
		{"write:user", "user", ActionCreate, false},
		{"read:payslip", "payslip", ActionView, false},
	}
	for _, tc := range cases {
		if got := CheckAPIScopePermission([]string{tc.scope}, tc.resource, tc.action); got != tc.want {
			t.Errorf("%s on %s:%s = %v, want %v", tc.scope, tc.resource, tc.action, got, tc.want)
		}
	}
}

func TestAreaBeyondCreator(t *testing.T) {
	view := func(resource string) [][2]string { return [][2]string{{resource, "view"}} }
	as := func(role string, branches ...string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{
			UserID: "u1", TenantID: "t1", CompanyID: "c1", Role: role, Held: tenant.Held(branches, nil),
		})
	}
	if why := AreaBeyondCreator(as("tenant_admin"), view("vendor")); why != "" {
		t.Errorf("an administrator is refused: %s", why)
	}
	if why := AreaBeyondCreator(as("accountant"), view("expense")); why != "" {
		t.Errorf("an accountant, who sees every claim, is refused: %s", why)
	}
	if AreaBeyondCreator(as("cashier"), view("expense")) == "" {
		t.Error("somebody who sees only their own claims may give a key everybody's")
	}
	if AreaBeyondCreator(as("inventory_manager", "w1"), view("stockcount")) == "" {
		t.Error("somebody held to a branch may give a key every branch")
	}
}

func TestAPIKeyWithExpensesReadsEveryonesClaims(t *testing.T) {
	key := func(scopes ...string) context.Context {
		claims := &Claims{UserID: "apikey:k1", TenantID: "t1", CompanyID: "c1", Role: "api_key", APIScopes: scopes}
		ctx := context.WithValue(context.Background(), ClaimsContextKey, claims)
		return tenant.WithScope(ctx, tenant.Scope{UserID: "apikey:k1", TenantID: "t1", CompanyID: "c1", Role: "api_key"})
	}
	claim := map[string]any{"id": "e1", "company_id": "c1", "created_by_id": "u7"}
	if !PassesDataScope(key("read:expense"), "Expense", claim) {
		t.Error("a key given expenses does not read a claim")
	}
	if PassesDataScope(key("read:sales"), "Expense", claim) {
		t.Error("a key that was not given expenses reads a claim")
	}
}
