package performance

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what goals and reviews keep about an employee.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "performance_goals", Of: pluginkit.PersonEmployee, Label: "Goals",
		Clear: []string{"name", "description"},
	},
	{
		Table: "performance_reviews", Of: pluginkit.PersonEmployee, Label: "Reviews",
		Clear: []string{"name", "description", "rejection_reason"},
	},
}
