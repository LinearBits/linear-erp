package ticketing

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what an event ticket keeps about the person who holds it.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "issued_tickets", Of: pluginkit.PersonCustomer, Label: "Event tickets",
		Clear: []string{"name", "description"},
	},
}
