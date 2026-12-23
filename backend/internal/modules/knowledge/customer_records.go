package knowledge

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the documents kept with a customer. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "documents", Column: "entity_id", Type: "entity_type", Label: "Documents"},
}
