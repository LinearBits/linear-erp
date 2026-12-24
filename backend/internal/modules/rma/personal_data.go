package rma

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what a return request keeps about the customer.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "rma_requests", Of: pluginkit.PersonCustomer, Label: "Return requests",
		Names: []string{"customer_name"},
		Clear: []string{"description", "reason", "rejection_reason", "close_reason", "custom_fields"},
	},
}
