package ticketing

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the event tickets a customer holds. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "issued_tickets", Label: "Event tickets"},
}
