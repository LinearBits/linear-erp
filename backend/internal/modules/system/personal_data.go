package system

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what notifications keep about the person who caused them.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "notifications", Of: pluginkit.PersonEmployee, Label: "Notices the employee caused",
		OnlyNamed: true,
		Where:     "t.actor_id = ANY ($3)",
		Names:     []string{"actor_name"},
		Clear:     []string{"actor_picture", "message"},
	},
}
