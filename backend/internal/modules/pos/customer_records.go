package pos

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the till's records of a customer, and the customer a till starts with. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "cashier_ledgers", Label: "Till ledger lines"},
	{Table: "pos_terminal_configs", Column: "default_customer_id"},
	{Table: "online_orders", Label: "Online orders"},
}
