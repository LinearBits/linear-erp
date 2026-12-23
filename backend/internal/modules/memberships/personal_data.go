package memberships

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what a membership keeps about the customer.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "members", Of: pluginkit.PersonCustomer, Label: "Memberships",
		Names: []string{"name"},
		Clear: []string{"description", "email", "phone", "suspension_reason"},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "t.status = 'active' AND NOT COALESCE(t.voided, false) AND NOT COALESCE(t.archived, false)", Reason: "Active memberships: %d. End them first."},
		},
	},
}
