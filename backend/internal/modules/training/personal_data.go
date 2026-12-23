package training

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what training keeps about an employee.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "training_enrollments", Of: pluginkit.PersonEmployee, Label: "Training",
		Clear: []string{"name", "description"},
	},
}
