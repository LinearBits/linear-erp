package finance

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are what a customer was billed, paid and was reminded of. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "invoices", Label: "Invoices"},
	{Table: "payments", Label: "Payments"},
	{Table: "transaction_ledgers"},
	{Table: "collection_notices", Label: "Payment reminders"},
}
