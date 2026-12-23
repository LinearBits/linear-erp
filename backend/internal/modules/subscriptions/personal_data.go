package subscriptions

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what a subscription keeps about the customer.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "customer_subscriptions", Of: pluginkit.PersonCustomer, Label: "Subscriptions",
		Names: []string{"customer_name"},
		Clear: []string{"description", "cancel_reason"},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "t.status IN ('pending', 'active', 'paused', 'overdue') AND NOT COALESCE(t.voided, false) AND NOT COALESCE(t.archived, false)", Reason: "Running subscriptions: %d. Cancel them first."},
		},
	},
}
