package bookings

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the bookings a customer made. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "appointments", Label: "Bookings"},
}
