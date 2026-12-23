package customers

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

const splitRecord = "it records how the balance of that card was once corrected"

// customerRecords are the history of a customer: they move when two customers
// are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "customer_transactions", Label: "Account movements"},
	{Table: "customer_interactions", Column: "entity_id", Type: "entity_type", Label: "Calls, messages and notes"},
	{Table: "customer_consents", Label: "Consent"},
	{Table: "customer_contacts", Label: "People to speak to"},
	{Table: "customer_enquiries", Label: "Enquiries"},
	{Table: "customer_balance_split_log", Stays: splitRecord},
	{Table: "customer_balance_split_review", Stays: splitRecord},
}
