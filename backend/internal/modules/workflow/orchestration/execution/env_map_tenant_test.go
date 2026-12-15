package execution

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/expressions"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// A run whose trigger names no workspace reads {{tenant.*}} from its env; a
// trigger that names one keeps it.
func TestWithRunTenant(t *testing.T) {
	env := nodes.Env{TenantID: "t-1", TenantName: "Nile Traders"}
	manual := withRunTenant(expressions.BuildEvalContext(map[string]any{}, nil, nil), env)
	if manual.Tenant["id"] != "t-1" || manual.Tenant["name"] != "Nile Traders" {
		t.Fatalf("manual run tenant = %v", manual.Tenant)
	}
	event := expressions.BuildEvalContext(map[string]any{"tenantId": "t-1", "tenantName": "From event"}, nil, nil)
	if got := withRunTenant(event, &env).Tenant["name"]; got != "From event" {
		t.Fatalf("event run tenant name = %v", got)
	}
	if got := withRunTenant(manual, nil).Tenant["name"]; got != "Nile Traders" {
		t.Fatalf("no env changed the tenant: %v", got)
	}
}
