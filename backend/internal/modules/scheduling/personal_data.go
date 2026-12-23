package scheduling

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what the roster keeps about an employee.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "shifts", Of: pluginkit.PersonEmployee, Label: "Shifts",
		Clear: []string{"name", "description"},
	},
}
