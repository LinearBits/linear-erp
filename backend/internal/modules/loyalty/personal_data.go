package loyalty

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what the loyalty programme keeps about a customer.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "loyalty_accounts", Of: pluginkit.PersonCustomer, Label: "Loyalty account",
		Names: []string{"name"},
		Clear: []string{"description"},
	},
	{
		Table: "loyalty_ledgers", Of: pluginkit.PersonCustomer, Label: "Loyalty points",
		Clear: []string{"name", "description", "notes"},
	},
}
