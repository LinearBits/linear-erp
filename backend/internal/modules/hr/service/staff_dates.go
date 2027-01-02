package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	staffDatesWindow    = 60
	maxStaffDatesWindow = 366
)

// staffDatesSQL are the dates of the company's current staff up to $3. A date
// is dealt with, and left out, once a later paper of the same kind, the next
// contract or a newer training certificate is on record; a probation period
// that passed counts only while the employee is still marked as on probation.
const staffDatesSQL = `
WITH staff AS (
	SELECT id, COALESCE(full_name, '') AS full_name, COALESCE(user_id::text, '') AS user_id,
		probation_end_date::date AS probation_end, LOWER(COALESCE(employment_status, 'active')) AS state
	FROM employees
	WHERE tenant_id = $1::uuid AND company_id = $2 AND deleted_at IS NULL AND NOT COALESCE(archived, false)
		AND LOWER(COALESCE(employment_status, 'active')) NOT IN ('terminated', 'resigned')
		AND ($5 = '' OR id = $5)
), dates AS (
	SELECT 'document' AS kind, d.id AS record_id, d.employee_id,
		CASE WHEN d.doc_type = 'other' THEN COALESCE(d.title, '') ELSE d.doc_type END AS what, d.expires_on AS due_on
	FROM employee_documents d
	WHERE d.tenant_id = $1::uuid AND d.company_id = $2 AND d.deleted_at IS NULL AND d.status <> 'rejected' AND d.expires_on <= $3::date
		AND NOT EXISTS (
			SELECT 1 FROM employee_documents n
			WHERE n.tenant_id = d.tenant_id AND n.company_id = d.company_id AND n.employee_id = d.employee_id AND n.id <> d.id
				AND n.doc_type = d.doc_type AND (d.doc_type <> 'other' OR LOWER(n.title) = LOWER(d.title))
				AND n.deleted_at IS NULL AND n.status <> 'rejected'
				AND (n.expires_on > d.expires_on OR (n.expires_on IS NULL AND n.created_at >= d.created_at)))
	UNION ALL
	SELECT 'contract', c.id, c.employee_id, c.contract_type, c.ends_on
	FROM employment_contracts c
	WHERE c.tenant_id = $1::uuid AND c.company_id = $2 AND c.deleted_at IS NULL AND c.ends_on <= $3::date
		AND NOT EXISTS (
			SELECT 1 FROM employment_contracts n
			WHERE n.tenant_id = c.tenant_id AND n.company_id = c.company_id AND n.employee_id = c.employee_id
				AND n.deleted_at IS NULL AND n.starts_on > c.starts_on)
	UNION ALL
	SELECT 'probation', s.id, s.id, '', s.probation_end
	FROM staff s
	WHERE s.probation_end <= $3::date AND (s.probation_end >= $4::date OR s.state = 'probation')
	UNION ALL
	SELECT 'training', e.id, e.employee_id, t.name, e.expires_at::date
	FROM training_enrollments e
	JOIN training_courses t ON t.id = e.course_id AND t.tenant_id = e.tenant_id AND t.company_id = e.company_id
	WHERE e.tenant_id = $1::uuid AND e.company_id = $2 AND e.status = 'completed' AND e.voided IS NOT TRUE AND NOT COALESCE(e.archived, false)
		AND e.expires_at <= $3::date
		AND NOT EXISTS (
			SELECT 1 FROM training_enrollments n
			WHERE n.tenant_id = e.tenant_id AND n.company_id = e.company_id AND n.course_id = e.course_id AND n.employee_id = e.employee_id
				AND n.id <> e.id AND n.status = 'completed' AND n.voided IS NOT TRUE AND NOT COALESCE(n.archived, false) AND n.completed_at > e.completed_at)
)
SELECT d.kind, d.record_id, d.employee_id, s.full_name, s.user_id, d.what, d.due_on
FROM dates d JOIN staff s ON s.id = d.employee_id
ORDER BY d.due_on, s.full_name, d.kind, d.record_id`

// staffDates reads the dates of the scoped company's staff that come up within
// days of today, and those that passed and were not dealt with.
func (s *StaffRecords) staffDates(ctx context.Context, today time.Time, days int, employeeID string) ([]types.StaffDate, error) {
	scope := tenant.FromContext(ctx)
	rows, err := postgres.Querier(ctx, s.deps.DB).Query(ctx, staffDatesSQL,
		scope.TenantID, scope.CompanyID, today.AddDate(0, 0, days).Format(time.DateOnly), today.Format(time.DateOnly), employeeID)
	if err != nil {
		return nil, fmt.Errorf("list staff dates: %w", err)
	}
	defer rows.Close()
	out := []types.StaffDate{}
	for rows.Next() {
		var d types.StaffDate
		var due time.Time
		if err := rows.Scan(&d.Kind, &d.RecordID, &d.EmployeeID, &d.EmployeeName, &d.UserID, &d.What, &due); err != nil {
			return nil, fmt.Errorf("list staff dates: %w", err)
		}
		d.DueOn = due.Format(time.DateOnly)
		d.DaysLeft = int(companyday.Date(due, time.UTC).Sub(today).Hours() / 24)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *StaffRecords) companyToday(ctx context.Context) time.Time {
	return companyday.Today(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID, s.deps.Now(ctx))
}

// GetStaffDatesComingUp lists the papers, contracts, probation periods and
// training of the employees the caller looks after that run out soon or
// already did.
func (s *StaffRecords) GetStaffDatesComingUp(ctx context.Context, req types.StaffDatesRequest) (*types.StaffDatesResponse, error) {
	days := req.WithinDays
	if days == 0 {
		days = staffDatesWindow
	}
	if days < 0 || days > maxStaffDatesWindow {
		return nil, apperr.Validation(fmt.Sprintf("within_days must be between 1 and %d", maxStaffDatesWindow))
	}
	today := s.companyToday(ctx)
	dates, err := s.staffDates(ctx, today, days, strings.TrimSpace(req.EmployeeID))
	if err != nil {
		return nil, err
	}
	if dates, err = s.visibleDates(ctx, dates); err != nil {
		return nil, err
	}
	return &types.StaffDatesResponse{Today: today.Format(time.DateOnly), Dates: dates}, nil
}

// visibleDates keeps the dates of employees whose records the caller may open.
func (s *StaffRecords) visibleDates(ctx context.Context, dates []types.StaffDate) ([]types.StaffDate, error) {
	if !plugincaps.SeesPartOfCompany(ctx, s.authz(), "employee") && !plugincaps.SeesPartOfCompany(ctx, s.authz(), documentResource) {
		return dates, nil
	}
	refs := make([]plugincaps.EntityRef, len(dates))
	for i, d := range dates {
		refs[i] = plugincaps.EntityRef{Entity: "Employee", ID: d.EmployeeID}
	}
	employees, err := plugincaps.GetEach(ctx, s.deps.CRUD, refs)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []types.StaffDate{}
	for i, d := range dates {
		visible, known := seen[d.EmployeeID]
		if !known {
			row := employees[refs[i]]
			visible = row != nil && s.records.InScope(ctx, "Employee", row)
			seen[d.EmployeeID] = visible
		}
		if visible {
			out = append(out, d)
		}
	}
	return out, nil
}
