package app

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openAPIPeopleCreateFixtures(
	t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	tenantID, companyID, userID string, refs map[string]string,
) map[string]map[string]any {
	t.Helper()

	employeeID := refs["employee"]
	var reviewerID string
	if err := pool.QueryRow(ctx, `SELECT employee_id FROM workspace_members WHERE id = $1 AND tenant_id = $2`, userID, tenantID).Scan(&reviewerID); err != nil {
		t.Fatalf("find performance review fixture reviewer: %v", err)
	}

	benefitPlanID, taskID, postingID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	timesheetID, trainingCourseID := uuid.NewString(), uuid.NewString()
	for _, fixture := range []struct {
		name, insert string
		args         []any
	}{
		{
			"active benefit plan",
			`INSERT INTO benefit_plans (id, tenant_id, company_id, name, plan_code, status)
			 VALUES ($1, $2, $3, 'Contract health benefit', 'OAPI-HEALTH', 'active')`,
			[]any{benefitPlanID, tenantID, companyID},
		},
		{
			"time log task",
			`INSERT INTO tasks (id, tenant_id, company_id, title, status)
			 VALUES ($1, $2, $3, 'Contract time task', 'todo')`,
			[]any{taskID, tenantID, companyID},
		},
		{
			"active job posting",
			`INSERT INTO job_postings (id, tenant_id, company_id, name, currency, status)
			 VALUES ($1, $2, $3, 'Contract quality engineer', 'USD', 'active')`,
			[]any{postingID, tenantID, companyID},
		},
		{
			"draft timesheet for entry",
			`INSERT INTO timesheets (id, tenant_id, company_id, employee_id, name, period_start, period_end, status)
			 VALUES ($1, $2, $3, $4, 'Contract entry timesheet', '2025-04-07', '2025-04-13', 'draft')`,
			[]any{timesheetID, tenantID, companyID, employeeID},
		},
		{
			"active training course",
			`INSERT INTO training_courses (id, tenant_id, company_id, name, course_code, status)
			 VALUES ($1, $2, $3, 'Contract safety course', 'OAPI-SAFETY', 'active')`,
			[]any{trainingCourseID, tenantID, companyID},
		},
	} {
		if _, err := pool.Exec(ctx, fixture.insert, fixture.args...); err != nil {
			t.Fatalf("seed %s: %v", fixture.name, err)
		}
	}

	return map[string]map[string]any{
		"benefitenrollment": {
			"employee_id": employeeID, "benefit_plan_id": benefitPlanID, "enrollment_date": "2025-04-07",
		},
		"employeedocument": {
			"employee_id": employeeID, "doc_type": "passport", "title": "Contract passport",
		},
		"timelog": {
			"employee_id": employeeID, "task_id": taskID, "hours": 2.5, "log_date": "2025-04-07T14:00:00Z",
		},
		"payrolltaxbracket": {
			"name": "Contract payroll bracket", "rate": 10, "up_to": 30000, "sort_order": 1,
		},
		"performancereview": {
			"employee_id": employeeID, "reviewer_id": reviewerID,
			"review_period_start": "2025-01-01", "review_period_end": "2025-03-31",
		},
		"jobapplication": {
			"job_posting_id": postingID, "candidate_name": "Contract Candidate", "candidate_email": "contract-candidate@example.test",
		},
		"timesheet": {
			"name": "Contract draft timesheet", "employee_id": employeeID,
			"period_start": "2025-04-14", "period_end": "2025-04-20",
		},
		"timesheetentry": {
			"timesheet_id": timesheetID, "work_date": "2025-04-07", "hours": 2.5,
		},
		"trainingenrollment": {
			"employee_id": employeeID, "course_id": trainingCourseID,
		},
		"customersubscription": {
			"customer_id": refs["customer"], "amount": 25, "billing_cycle": "monthly", "currency": "USD",
		},
	}
}
