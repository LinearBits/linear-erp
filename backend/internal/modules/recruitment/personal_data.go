package recruitment

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what the application a hired person came in with keeps about them.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "job_applications", Of: pluginkit.PersonEmployee, Label: "Job application",
		Names: []string{"candidate_name"},
		Clear: []string{"name", "description", "candidate_email", "resume_url", "external_id"},
	},
	{
		Table: "interview_canvas_sessions", Of: pluginkit.PersonEmployee, Label: "Interviews",
		Where:    "t.job_application_id IN (SELECT j.id FROM job_applications j WHERE j.tenant_id = $1 AND j.employee_id = $2)",
		Clear:    []string{"canvas", "notes", "rubric"},
		Internal: []string{"notes", "rubric", "guest_token"},
	},
}
