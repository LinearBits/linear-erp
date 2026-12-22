package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// runPlace is where a run stands among the company's others: its period and,
// for runs that share days (an off-cycle or final run and the regular one),
// when it was made. A run being made has no id and comes last.
type runPlace struct {
	id      string
	period  payrollPeriod
	created time.Time
}

// Later runs consume earlier tax, leave, hours and pay items. Their inputs
// must be approved first and cannot be removed until dependent later runs are
// undone. A later run is one of a later period, or one made later that shares
// days with this one.
func checkPayrollChronology(ctx context.Context, crud plugincaps.CRUDPort, tenantID, companyID string, place runPlace, checkEarlier bool) error {
	runID, period := place.id, place.period
	filter := map[string]any{"tenant_id": tenantID, "company_id": companyID, "__skip_total": true}
	const pageSize int32 = 100
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := crud.List(ctx, "PayrollRun", filter, pageSize, offset)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if mapString(row, "id") == runID || payrollRunIsDead(row) {
				continue
			}
			if period.start.IsZero() || period.end.IsZero() {
				return apperr.Validation("payroll run has no pay period; verify its dates before changing a company with other payroll runs")
			}
			start, hasStart := mapDate(row, "period_start")
			end, hasEnd := mapDate(row, "period_end")
			if hasStart && start.After(period.end) {
				return apperr.Conflict("a later payroll run depends on this period; cancel or reverse the later run first: " + mapString(row, "run_number"))
			}
			earlier := hasEnd && end.Before(period.start)
			if hasStart && hasEnd && !earlier {
				if runID != "" && !place.created.IsZero() && conv.ToTime(row["created_at"]).After(place.created) {
					return apperr.Conflict("a later payroll run depends on this one; cancel or reverse the later run first: " + mapString(row, "run_number"))
				}
				earlier = true
			}
			if checkEarlier && earlier {
				switch strings.ToLower(strings.TrimSpace(mapString(row, "status"))) {
				case runApproved, runPartlyPaid, runPaid:
				default:
					return apperr.Conflict("approve or cancel the earlier payroll run before calculating this period: " + mapString(row, "run_number"))
				}
			}
		}
		if len(rows) < int(pageSize) {
			return nil
		}
	}
}

func checkStoredPayrollChronology(ctx context.Context, crud plugincaps.CRUDPort, tenantID, companyID string, run map[string]any, checkEarlier bool) error {
	start, hasStart := mapDate(run, "period_start")
	end, hasEnd := mapDate(run, "period_end")
	if hasStart && hasEnd && end.Before(start) {
		return apperr.Validation("payroll run has an invalid pay period")
	}
	return checkPayrollChronology(ctx, crud, tenantID, companyID, runPlace{id: mapString(run, "id"), period: payrollPeriod{start: start, end: end}, created: conv.ToTime(run["created_at"])}, checkEarlier)
}

func payrollCompanyLock(ctx context.Context, tenantID, companyID string) error {
	return lockKey(ctx, "payroll_run:"+tenantID+":"+companyID)
}
