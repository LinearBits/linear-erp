package service

import (
	"context"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Later periods consume earlier tax, leave and hours. Their inputs must be
// approved first and cannot be removed until dependent later runs are undone.
func checkPayrollChronology(ctx context.Context, crud plugincaps.CRUDPort, tenantID, companyID, runID string, period payrollPeriod, checkEarlier bool) error {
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
			if checkEarlier && hasEnd && end.Before(period.start) {
				switch strings.ToLower(strings.TrimSpace(mapString(row, "status"))) {
				case runApproved, runPaid:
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
	return checkPayrollChronology(ctx, crud, tenantID, companyID, mapString(run, "id"), payrollPeriod{start: start, end: end}, checkEarlier)
}

func payrollCompanyLock(ctx context.Context, tenantID, companyID string) error {
	return lockKey(ctx, "payroll_run:"+tenantID+":"+companyID)
}
