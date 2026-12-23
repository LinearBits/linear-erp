package timesheets

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what timesheets and time logs keep about an employee.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "timesheets", Of: pluginkit.PersonEmployee, Label: "Timesheets",
		Clear: []string{"description", "rejection_reason", "reopen_reason"},
	},
	{
		Table: "timesheet_entries", Of: pluginkit.PersonEmployee, Label: "Hours worked",
		Clear: []string{"description"},
	},
	{
		Table: "time_logs", Of: pluginkit.PersonEmployee, Label: "Time logs",
		Names: []string{"user_name"},
		Clear: []string{"description"},
	},
}
