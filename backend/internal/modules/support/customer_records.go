package support

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the cases a customer opened. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "support_cases", Label: "Support cases"},
}
