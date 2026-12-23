package rma

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the returns a customer asked for. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "rma_requests", Label: "Return requests"},
}
