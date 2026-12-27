package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/hr/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// EmploymentDayJob does what falls due on a calendar day of the people suite,
// across tenants: planned pay and job changes take effect on their first day,
// and an employment ends once its last working day is over. It asks what is due
// so far, so a missed run is caught up and a repeated one finds nothing.
type EmploymentDayJob struct {
	pool          db.Pool
	svc           *DefaultService
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool
	now           func() time.Time
}

// dueEmployment is an employee with something due, by their company's calendar.
type dueEmployment struct {
	tenantID, companyID, employeeID, changeID string
	day                                       time.Time
	timezone                                  string
}

const dueChangesSQL = `
SELECT c.tenant_id::text, c.company_id, c.employee_id, c.id, c.effective_from, COALESCE(co.timezone, '')
FROM employee_changes c
JOIN companies co ON co.id = c.company_id AND co.tenant_id = c.tenant_id AND co.deleted_at IS NULL
WHERE c.status = 'scheduled' AND c.effective_from <= $1::date
ORDER BY c.effective_from, c.created_at, c.id`

// A last day that nobody marked as a departure (leaving_status) ends the
// employment only while it is recent: an older one is a record left untidy or a
// contract that went on, and a person decides what it means (ProfileBanner).
var dueLeaversSQL = `
SELECT e.tenant_id::text, e.company_id, e.id, '', e.termination_date + 1, COALESCE(co.timezone, '')
FROM employees e
JOIN companies co ON co.id = e.company_id AND co.tenant_id = e.tenant_id AND co.deleted_at IS NULL
WHERE e.termination_date IS NOT NULL AND e.termination_date < $1::date AND e.deleted_at IS NULL
	AND e.employment_status NOT IN ('terminated', 'resigned')
	AND (e.leaving_status IS NOT NULL OR e.termination_date >= $1::date - ` + strconv.Itoa(types.UnmarkedLastDayDays+1) + `)
ORDER BY e.termination_date, e.id`

// NewEmploymentDayJob builds the job. pool must reach every tenant (the job
// pool); planned changes wait where pluginEnabled says HR is off.
func NewEmploymentDayJob(pool db.Pool, svc Service, pluginEnabled func(ctx context.Context, tenantID, pluginID string) bool) *EmploymentDayJob {
	impl, _ := svc.(*DefaultService)
	return &EmploymentDayJob{pool: pool, svc: impl, pluginEnabled: pluginEnabled, now: time.Now}
}

// Run does what is due now.
func (j *EmploymentDayJob) Run(ctx context.Context) error { return j.RunAt(ctx, j.now()) }

// RunAt is Run as of now. An employee whose change or departure fails, or is
// refused by a rule of the company, does not stop the others, and is tried again
// on the next run. A refusal is no failure of the run.
func (j *EmploymentDayJob) RunAt(ctx context.Context, now time.Time) error {
	if j.pool == nil || j.svc == nil {
		return errors.New("the employment day job needs a database and the HR service")
	}
	applied, changeErr := j.each(ctx, now, "apply change", dueChangesSQL, true, j.svc.applyDueChange)
	// Somebody who has left loses their sign-in also where HR is off.
	ended, leaverErr := j.each(ctx, now, "end employment", dueLeaversSQL, false, j.svc.endDueEmployment)
	if applied > 0 || ended > 0 {
		logging.InfraEvent(ctx, slog.LevelInfo, "hr.employment_day.run_completed",
			slog.Int("changes_applied", applied), slog.Int("employments_ended", ended))
	}
	return errors.Join(changeErr, leaverErr)
}

func (j *EmploymentDayJob) each(ctx context.Context, now time.Time, step, query string, needsHR bool, act func(context.Context, dueEmployment) error) (int, error) {
	// Tomorrow by UTC covers every timezone's today; each employee then waits
	// for their own company's.
	due, err := j.due(ctx, query, now.UTC().AddDate(0, 0, 1))
	if err != nil {
		return 0, fmt.Errorf("%s: list: %w", step, err)
	}
	done, failed := 0, 0
	for _, d := range due {
		if d.day.After(companyday.Date(now, companyday.LocationNamed(d.timezone))) {
			continue
		}
		if needsHR && !pluginkit.CompanyHasApps(ctx, j.pluginEnabled, d.tenantID, d.companyID, "hr") {
			continue
		}
		// The change was allowed when somebody planned it; the job carries it
		// out for the whole company.
		scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: d.tenantID, CompanyID: d.companyID, Role: "tenant_admin"})
		if err := act(scoped, d); err != nil {
			level, event := slog.LevelInfo, "hr.employment_day.kept_by_rule"
			if !rulehooks.IsRefusal(err) {
				failed++
				level, event = slog.LevelWarn, "hr.employment_day.failed"
			}
			logging.InfraEvent(ctx, level, event, logging.ErrorAttr(err), slog.String("step", step),
				slog.String("tenant_id", d.tenantID), slog.String("company_id", d.companyID), slog.String("employee_id", d.employeeID))
			continue
		}
		done++
	}
	if failed > 0 {
		return done, fmt.Errorf("%s: %d failed", step, failed)
	}
	return done, nil
}

func (j *EmploymentDayJob) due(ctx context.Context, query string, before time.Time) ([]dueEmployment, error) {
	rows, err := j.pool.Query(tenant.BypassContext(ctx), query, before.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dueEmployment
	for rows.Next() {
		var d dueEmployment
		if err := rows.Scan(&d.tenantID, &d.companyID, &d.employeeID, &d.changeID, &d.day, &d.timezone); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// applyDueChange puts a planned change whose day has come into force. One that
// cannot be (the new manager has left) keeps the reason and stays planned.
func (s *DefaultService) applyDueChange(ctx context.Context, d dueEmployment) error {
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.lockEmployeeChanges(txCtx, d.employeeID); err != nil {
			return err
		}
		change, err := s.changeByID(txCtx, d.changeID, true)
		if err != nil || change.Status != types.EmployeeChangeScheduled {
			return err
		}
		employee, err := s.employeeInScope(txCtx, d.employeeID)
		if err != nil {
			return err
		}
		if left, ok := mapDate(employee, "termination_date"); ok && change.EffectiveFrom > left.Format(time.DateOnly) {
			return s.cancelChanges(txCtx, d.employeeID, change.ID, "", "the employee leaves before this day")
		}
		if err := s.refuseBeforeEarlierChange(txCtx, *change); err != nil {
			return err
		}
		_, err = s.applyChange(txCtx, employee, *change)
		return err
	})
	if err != nil {
		reason := "the change could not be saved"
		var appErr *apperr.AppError
		if errors.As(err, &appErr) && appErr.Message != "" {
			reason = appErr.Message
		}
		return errors.Join(err, s.noteChangeProblem(ctx, d.changeID, reason))
	}
	return nil
}

// endDueEmployment ends an employment whose last working day is over: the save
// drops the till PIN and badge, closes the login and tells the other modules, as
// it does when somebody ends it by hand.
func (s *DefaultService) endDueEmployment(ctx context.Context, d dueEmployment) error {
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.lockEmployeeChanges(txCtx, d.employeeID); err != nil {
			return err
		}
		employee, err := s.employeeInScope(txCtx, d.employeeID)
		if err != nil {
			return err
		}
		if endsEmployment(employee["employment_status"]) || !companyday.Over(employee["termination_date"], d.day) {
			return nil
		}
		status := conv.AsString(employee["leaving_status"])
		if status == "" {
			status = "terminated"
		}
		_, err = s.employees.Update(endingEmploymentNow(txCtx), d.employeeID, map[string]any{"employment_status": status})
		return err
	})
}
