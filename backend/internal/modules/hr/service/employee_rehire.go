package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// earlierPaySQL is what was paid of the employment $4 to $5: a settlement or a
// final run closed it, a run pays its last day, and the last day the company's
// regular runs reach.
const earlierPaySQL = `
WITH paid AS (
	SELECT COALESCE(NULLIF(r.run_type, ''), 'regular') AS run_type
	FROM payslips p
	JOIN payroll_runs r ON r.id = p.payroll_run_id AND r.tenant_id = p.tenant_id AND r.company_id = p.company_id
	WHERE p.tenant_id = $1::uuid AND p.company_id = $2 AND p.employee_id = $3 AND p.status <> 'cancelled'
		AND r.status NOT IN ('cancelled', 'error') AND $5::date BETWEEN r.period_start AND r.period_end
)
SELECT
	EXISTS (SELECT 1 FROM final_settlements WHERE tenant_id = $1::uuid AND company_id = $2 AND employee_id = $3 AND status <> 'cancelled' AND last_day >= $4::date)
		OR EXISTS (SELECT 1 FROM paid WHERE run_type = 'final'),
	EXISTS (SELECT 1 FROM paid WHERE run_type IN ('regular', 'final')),
	(SELECT max(period_end) FROM payroll_runs WHERE tenant_id = $1::uuid AND company_id = $2
		AND COALESCE(NULLIF(run_type, ''), 'regular') = 'regular' AND status NOT IN ('cancelled', 'error'))`

// keepsHireDate reports whether a leaver moved back to work never stopped
// working: they are back by the day after their last one, and nothing closed
// that employment. Otherwise new dates replace the old ones, and payroll could
// no longer pay the days before the old last day: they are paid first, or the
// save names the hire date.
func (s *DefaultService) keepsHireDate(ctx context.Context, id string, stored map[string]any) (bool, error) {
	lastDay, ok := mapDate(stored, "termination_date")
	if !ok {
		return false, nil
	}
	today := leaveDate(s.companyToday(ctx))
	hired, hasHired := mapDate(stored, "hire_date")
	noGap := hasHired && !today.After(lastDay.AddDate(0, 0, 1))
	if s.deps.DB == nil {
		return noGap, nil
	}
	if !hasHired {
		hired = lastDay
	}
	var closed, paid bool
	var reached *time.Time
	if err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, earlierPaySQL, conv.AsString(stored["tenant_id"]), conv.AsString(stored["company_id"]), id,
		hired.Format(time.DateOnly), lastDay.Format(time.DateOnly)).Scan(&closed, &paid, &reached); err != nil {
		return false, err
	}
	if noGap && !closed {
		return true, nil
	}
	// A run past the last day had its turn; without any, an old leaver was paid
	// before the company kept its payroll here.
	due := today.AddDate(0, 0, -31)
	if reached != nil {
		due = leaveDate(*reached)
	}
	hourly := strings.EqualFold(strings.TrimSpace(conv.AsString(stored["salary_type"])), salaryTypeHourly)
	if paid || hourly || !(conv.ToFloat64(stored["salary"]) > 0) || !lastDay.After(due) {
		return false, nil
	}
	return false, apperr.Conflict(fmt.Sprintf("their pay up to %s is not calculated yet. Run their final pay first, or enter the new hire date", lastDay.Format(time.DateOnly))).
		WithDetails(map[string]any{"field": "hire_date", "reason": "earlier_days_unpaid"})
}
