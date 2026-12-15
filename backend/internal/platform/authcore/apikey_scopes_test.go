package authcore

import "testing"

// BWC-002: company API keys must match resource:action scopes at every trust boundary.
func TestCheckAPIScopePermission_TenantCompanyScopedActions(t *testing.T) {
	tests := []struct {
		name     string
		scopes   []string
		resource string
		action   Action
		want     bool
	}{
		{name: "inventory scope reads product", scopes: []string{"read:inventory"}, resource: "product", action: ActionView, want: true},
		{name: "read scope cannot create product", scopes: []string{"read:inventory"}, resource: "product", action: ActionCreate, want: false},
		{name: "write inventory creates product", scopes: []string{"write:inventory"}, resource: "product", action: ActionCreate, want: true},
		{name: "write inventory cannot delete product", scopes: []string{"write:inventory"}, resource: "product", action: ActionDelete, want: false},
		{name: "inventory cannot read finance", scopes: []string{"read:inventory"}, resource: "invoice", action: ActionView, want: false},
		{name: "finance scope reads invoice", scopes: []string{"read:finance"}, resource: "invoice", action: ActionView, want: true},
		{name: "scopes cannot manage roles", scopes: []string{"write:inventory", "write:sales", "write:finance"}, resource: "role", action: ActionManage, want: false},
		{name: "read inventory allowed", scopes: []string{"read:inventory"}, resource: "inventory", action: ActionView, want: true},
		{name: "read alias view", scopes: []string{"read:sale"}, resource: "sale", action: ActionView, want: true},
		{name: "write covers create", scopes: []string{"write:sale"}, resource: "sale", action: ActionCreate, want: true},
		{name: "missing scope", scopes: []string{"read:inventory"}, resource: "sale", action: ActionView, want: false},
		{name: "empty scopes fail closed", scopes: nil, resource: "product", action: ActionView, want: false},
		{name: "wrong action", scopes: []string{"read:product"}, resource: "product", action: ActionDelete, want: false},
		{name: "literal user scope grants nothing", scopes: []string{"write:user"}, resource: "user", action: ActionEdit, want: false},
		{name: "literal role scope grants nothing", scopes: []string{"write:role"}, resource: "role", action: ActionCreate, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CheckAPIScopePermission(tc.scopes, tc.resource, tc.action); got != tc.want {
				t.Fatalf("CheckAPIScopePermission(%v, %q, %q) = %v, want %v", tc.scopes, tc.resource, tc.action, got, tc.want)
			}
		})
	}
}
