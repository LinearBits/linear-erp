package reservations

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what a table reservation keeps about the guest.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "reservations", Of: pluginkit.PersonCustomer, Label: "Table reservations",
		Names: []string{"name"},
		Clear: []string{"description", "contact_phone", "contact_email", "cancellation_reason", "deposit_note"},
	},
}
