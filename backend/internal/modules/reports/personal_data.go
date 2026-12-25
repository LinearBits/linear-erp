package reports

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData: a report that goes out by email names the addresses it goes to.
// It cannot go on without one, so somebody has to choose who gets it instead.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "report_schedules", Of: pluginkit.PersonEmployee, Label: "Reports sent to them by email",
		Where: `EXISTS (SELECT 1 FROM workspace_members u, unnest(t.recipients) AS mail (address)
			WHERE u.id::text = ANY ($3) AND lower(u.email) = lower(mail.address))`,
		Internal: []string{"recipients"},
		Blockers: []pluginkit.PersonalBlocker{
			{Where: "TRUE", Reason: "Reports still emailed to them: %d. Take their address out under Reports > Email schedules first."},
		},
	},
}
