package tickets

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the tickets a customer opened. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "tickets", Label: "Support tickets"},
}
