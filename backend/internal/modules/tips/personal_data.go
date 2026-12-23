package tips

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what tips keep about an employee.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "tip_entries", Of: pluginkit.PersonEmployee, Label: "Tips",
		Clear: []string{"description"},
	},
}
