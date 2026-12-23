package finance

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are what a customer was billed, paid and was reminded of. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "invoices", Label: "Invoices"},
	{Table: "einvoice_documents"},
	{Table: "payments", Label: "Payments"},
	{Table: "transaction_ledgers"},
	{Table: "collection_notices", Label: "Payment reminders"},
	{
		Table: "intercompany_partners",
		Blockers: []pluginkit.CustomerBlocker{{
			When:   "(SELECT count(*) FROM intercompany_partners p WHERE p.tenant_id = @tenant AND p.customer_id IN (@keep, @joined)) > 1",
			Reason: "Both customers stand for another company of this workspace. Under Finance, Between companies, take one of them off its company first.",
		}},
	},
}
