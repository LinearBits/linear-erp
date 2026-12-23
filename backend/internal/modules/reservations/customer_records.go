package reservations

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the tables a customer reserved. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "reservations", Label: "Table reservations"},
}
