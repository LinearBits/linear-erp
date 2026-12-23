package b2b

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the trade contracts of a customer. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "b2b_contracts", Label: "Trade contracts"},
}
