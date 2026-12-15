package authcore

import "testing"

// Managers and supervisors run the box office: issueTicket and redeemTicket
// need issuedticket:edit, the issue form needs create, void needs edit.
func TestBoxOfficeRolesIssueAndRedeemTickets(t *testing.T) {
	for _, role := range []string{"manager", "supervisor"} {
		for _, action := range []Action{ActionView, ActionCreate, ActionEdit} {
			for _, resource := range []string{"issuedticket", "issued_tickets"} {
				if !HasPermission(role, resource, action) {
					t.Errorf("%s should have %s %s", role, resource, action)
				}
			}
		}
		if !HasPermission(role, "tickettype", ActionView) || !HasPermission(role, "event", ActionView) {
			t.Errorf("%s should read ticket types and events", role)
		}
		if HasPermission(role, "issuedticket", ActionDelete) {
			t.Errorf("%s must not delete issued tickets", role)
		}
	}
	if HasPermission("supervisor", "tickettype", ActionEdit) {
		t.Error("supervisors sell tickets but do not edit ticket types")
	}
	for _, role := range []string{"cashier", "sales_rep", "inventory_staff", "viewer", "accountant"} {
		if HasPermission(role, "issuedticket", ActionEdit) {
			t.Errorf("%s must not issue or redeem tickets", role)
		}
	}
}
