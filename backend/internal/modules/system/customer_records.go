package system

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the emails and notices about a customer. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "outbound_emails", Column: "entity_id", Type: "entity_type", Label: "Emails"},
	{Table: "notifications", Column: "entity_id", Type: "entity_type"},
}
