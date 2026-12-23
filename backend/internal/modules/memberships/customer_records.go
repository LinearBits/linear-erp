package memberships

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the memberships a customer holds. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "members", Label: "Memberships"},
}
