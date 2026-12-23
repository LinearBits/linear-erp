package commissions

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what commissions keep about an employee.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "commission_entries", Of: pluginkit.PersonEmployee, Label: "Commissions",
		Clear: []string{"description", "adjustment_reason"},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "t.status IN ('pending', 'approved') AND NOT COALESCE(t.voided, false)", Reason: "Commissions not paid yet: %d. Pay or void them first."},
		},
	},
}
