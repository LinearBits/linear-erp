package attachments

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the files kept with a customer. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "record_attachments", Column: "entity_id", Type: "entity_type", Label: "Files"},
}
