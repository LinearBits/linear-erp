package collaboration

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what tasks and comments keep about the people who wrote them.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "comments", Of: pluginkit.PersonEmployee, Label: "Comments",
		Where: "t.created_by_id = ANY ($3)",
		Names: []string{"user_name"},
		Work:  true,
	},
	{
		Table: "tasks", Of: pluginkit.PersonEmployee, Label: "Tasks",
		Where: "t.assigned_to = ANY ($3)",
		Names: []string{"assigned_to_name"},
		Work:  true,
	},
	{
		Table: "tasks", Of: pluginkit.PersonEmployee, Label: "Tasks the employee gave to others",
		OnlyNamed: true,
		Where:     "t.assigned_by = ANY ($3)",
		Names:     []string{"assigned_by_name"},
	},
	{
		Table: "comments", Of: pluginkit.PersonCustomer, Label: "Comments about the customer",
		Where:    "t.entity_type ILIKE 'customer' AND t.entity_id = $2",
		Names:    []string{"linked_entity_name"},
		Clear:    []string{"content"},
		Internal: []string{"user_name", "content"},
	},
	{
		Table: "tasks", Of: pluginkit.PersonCustomer, Label: "Tasks about the customer",
		OnlyNamed: true,
		Where:     "t.linked_entity_type ILIKE 'customer' AND t.linked_entity_id = $2",
		Names:     []string{"linked_entity_name"},
	},
}
