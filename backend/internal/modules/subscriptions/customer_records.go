package subscriptions

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the subscriptions a customer has. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "customer_subscriptions", Label: "Subscriptions"},
}
