package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// payrollYearToDate sums, per employee, the taxable pay and tax of the
// company's payslips of earlier periods in the (calendar) tax year of the
// run's period (cancelled payslips excluded), with the start of the
// employee's first such payslip (not before 1 January).
func payrollYearToDate(ctx context.Context, crudPort plugincaps.CRUDPort, tenantID, companyID, runID string, period payrollPeriod, decimals int) (map[string]yearToDate, error) {
	out := map[string]yearToDate{}
	yearStart := time.Date(period.end.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	if !period.start.After(yearStart) {
		return out, nil
	}
	filter := map[string]any{
		"company_id":   companyID,
		"period_end":   map[string]any{"$gte": yearStart.Format(time.DateOnly), "$lt": period.start.Format(time.DateOnly)},
		"__skip_total": true,
	}
	if tenantID != "" {
		filter["tenant_id"] = tenantID
	}
	batch := int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += batch {
		page, _, err := crudPort.List(ctx, "Payslip", filter, batch, offset)
		if err != nil {
			return nil, fmt.Errorf("list year-to-date payslips: %w", err)
		}
		for _, slip := range page {
			switch strings.ToLower(strings.TrimSpace(mapString(slip, "status"))) {
			case "finalized", "paid":
			default:
				continue
			}
			end, ok := mapDate(slip, "period_end")
			if !ok || end.Before(yearStart) || !end.Before(period.start) || mapString(slip, "payroll_run_id") == runID {
				continue
			}
			taxable, okTaxable := mapFloatOK(slip, "taxable_pay")
			tax, okTax := mapFloatOK(slip, "tax_amount")
			if !okTaxable || !okTax {
				return nil, fmt.Errorf("payslip %s has non-numeric taxable pay or tax", mapString(slip, "id"))
			}
			emp := mapString(slip, "employee_id")
			y := out[emp]
			if start, ok := mapDate(slip, "period_start"); ok {
				if start.Before(yearStart) {
					start = yearStart
				}
				if y.from.IsZero() || start.Before(y.from) {
					y.from = start
				}
			}
			y.taxable = money.Round(y.taxable+taxable, decimals)
			y.tax = money.Round(y.tax+tax, decimals)
			out[emp] = y
		}
		if len(page) < int(batch) {
			break
		}
	}
	return out, nil
}
