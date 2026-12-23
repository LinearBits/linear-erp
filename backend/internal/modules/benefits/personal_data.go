package benefits

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what a benefit keeps about an employee.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "benefit_enrollments", Of: pluginkit.PersonEmployee, Label: "Benefits",
		Clear: []string{"name", "description", "termination_reason"},
	},
}
