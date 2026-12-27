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
// company's other issued payslips in the (calendar) tax year of the run's
// period, up to and including the period itself: an off-cycle or final run
// may share it. from and to are the days of the year their regular pay
// covered (not before 1 January).
func payrollYearToDate(ctx context.Context, crudPort plugincaps.CRUDPort, tenantID, companyID, runID string, period payrollPeriod, decimals int) (map[string]yearToDate, error) {
	out := map[string]yearToDate{}
	yearStart := time.Date(period.end.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	filter := map[string]any{
		"company_id":   companyID,
		"period_end":   map[string]any{"$gte": yearStart.Format(time.DateOnly)},
		"period_start": map[string]any{"$lte": period.end.Format(time.DateOnly)},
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
			start, hasStart := mapDate(slip, "period_start")
			end, hasEnd := mapDate(slip, "period_end")
			if !hasEnd || end.Before(yearStart) || end.Year() != yearStart.Year() || mapString(slip, "payroll_run_id") == runID ||
				(hasStart && start.After(period.end)) || (!hasStart && !end.Before(period.start)) {
				continue
			}
			taxable, okTaxable := mapFloatOK(slip, "taxable_pay")
			oneOff, okOneOff := mapFloatOK(slip, "one_off_taxable")
			tax, okTax := mapFloatOK(slip, "tax_amount")
			base, okBase := mapFloatOK(slip, "base_salary")
			if !okTaxable || !okTax || !okOneOff || !okBase {
				return nil, fmt.Errorf("payslip %s has non-numeric pay or tax", mapString(slip, "id"))
			}
			emp := mapString(slip, "employee_id")
			y := out[emp]
			// A payslip of pay items only does not make its days paid days. It
			// has no regular pay, taxed or not, and nobody's pay by the hour.
			_, regular := slip["is_hourly"].(bool)
			if itemsOnly := !regular && base == 0 && money.ToMinor(taxable, decimals) == money.ToMinor(oneOff, decimals); !itemsOnly {
				if hasStart {
					if start.Before(yearStart) {
						start = yearStart
					}
					paidTo := end
					if through, ok := mapDate(slip, "salary_paid_through"); ok && through.Before(paidTo) {
						paidTo = through
					}
					switch {
					case y.from.IsZero() || start.Before(y.from):
						y.from, y.firstEnd = start, paidTo
					case start.Equal(y.from) && paidTo.Before(y.firstEnd):
						y.firstEnd = paidTo
					}
				}
				if end.After(y.to) {
					y.to = end
				}
			}
			y.taxable = money.Round(y.taxable+taxable, decimals)
			y.oneOff = money.Round(y.oneOff+oneOff, decimals)
			y.tax = money.Round(y.tax+tax, decimals)
			out[emp] = y
		}
		if len(page) < int(batch) {
			break
		}
	}
	return out, nil
}
