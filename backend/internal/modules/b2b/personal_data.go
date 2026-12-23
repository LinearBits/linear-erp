package b2b

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what a trade contract keeps about the customer.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "b2b_contracts", Of: pluginkit.PersonCustomer, Label: "Trade contracts",
		Clear: []string{"name", "description", "termination_reason"},
	},
}
