package authcore

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// An employee works for the company without running any of it: their own hours
// and leave come from self-service functions, and no grant opens the records.
func TestEmployeeReadsNoCompanyRecords(t *testing.T) {
	for _, resource := range []string{
		"employee", "hr", "user", "sale", "salesorder", "invoice", "payment", "customer",
		"customertransaction", "vendor", "product", "stocklevel", "account", "journalentry",
		"report", "dashboard", "register", "cashiersession", "pos", "accesscontrol", "pricelist",
	} {
		for _, action := range []Action{ActionView, ActionCreate, ActionEdit, ActionApprove, ActionAccess} {
			if HasPermission("employee", resource, action) {
				t.Errorf("employee must not hold %s:%s", resource, action)
			}
		}
	}
	for _, resource := range []string{"company", "companysettings", "module", "notification", "task"} {
		if !HasPermission("employee", resource, ActionView) {
			t.Errorf("employee should hold %s:view", resource)
		}
	}
	if got := DataScopeType(tenant.WithScope(t.Context(), tenant.Scope{Role: "employee"}), ""); got != "own" {
		t.Errorf("employee data scope = %q, want own", got)
	}
}

// Assignments check a role against both copies of the ranks: one that differs
// refuses a grant the other allows.
func TestBothRankTablesAgree(t *testing.T) {
	for role := range roleRegistry {
		if got, want := AssignmentLevel(role), rolelevel.AssignmentLevel(role); got != want {
			t.Errorf("%s ranks %d here and %d in rolelevel", role, got, want)
		}
	}
}
