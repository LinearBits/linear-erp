package support

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what a support case keeps about the customer.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "support_cases", Of: pluginkit.PersonCustomer, Label: "Support cases",
		Clear: []string{"name", "description", "subject", "resolution"},
	},
}
