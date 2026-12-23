package collaboration

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// customerRecords are the comments, tasks and boards about a customer. They move when two
// customers are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "comments", Column: "entity_id", Type: "entity_type", Label: "Comments"},
	{Table: "comments", Column: "linked_entity_id", Type: "linked_entity_type"},
	{Table: "tasks", Column: "linked_entity_id", Type: "linked_entity_type", Label: "Tasks"},
	{Table: "collab_boards", Column: "linked_entity_id", Type: "linked_entity_type"},
}
