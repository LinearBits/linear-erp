package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// payrollTaxBracketEntity is the payroll plugin's per-company tax table
// (payroll_tax_brackets). hr reads it through the CRUD port by name so it does
// not depend on the payroll module.
const payrollTaxBracketEntity = "PayrollTaxBracket"

const maxPayrollTaxBrackets = 200

// loadCompanyTaxBrackets reads the company's active tax table, which the
// company sets up on the Tax Brackets page (nothing is assumed for it). A run cannot guess a
// table: no active band, or no open-ended top band, is an error. A company
// without income tax keeps a single 0% open-ended band.
func loadCompanyTaxBrackets(ctx context.Context, crudPort plugincaps.CRUDPort, tenantID, companyID string) ([]TaxBracket, error) {
	filter := map[string]any{"company_id": companyID, "is_active": true}
	if tenantID != "" {
		filter["tenant_id"] = tenantID
	}
	const pageSize int32 = 100
	var rows []map[string]any
	for {
		batch, total, err := crudPort.List(ctx, payrollTaxBracketEntity, filter, pageSize, int32(len(rows)))
		if err != nil {
			return nil, fmt.Errorf("load tax brackets: %w", err)
		}
		if total > maxPayrollTaxBrackets || len(rows)+len(batch) > maxPayrollTaxBrackets {
			return nil, fmt.Errorf("tax bracket table exceeds %d rows", maxPayrollTaxBrackets)
		}
		rows = append(rows, batch...)
		if len(batch) == 0 || int32(len(batch)) < pageSize || (total > 0 && int64(len(rows)) >= total) {
			break
		}
	}
	brackets, err := taxBracketsFromRows(rows)
	if err != nil {
		return nil, err
	}
	if len(brackets) == 0 {
		return nil, apperr.Validation("Payroll needs income tax bands: add them under Payroll → Tax Brackets (one 0% band with no upper limit means no income tax)")
	}
	if brackets[len(brackets)-1].UpTo != math.MaxFloat64 {
		return nil, apperr.Validation(fmt.Sprintf("the top tax bracket must have no upper limit, otherwise income above %v would be untaxed", brackets[len(brackets)-1].UpTo))
	}
	return brackets, nil
}

// taxBracketsFromRows converts stored rows to the calculation's bands, ordered
// by upper bound with the open-ended band (up_to NULL) last. Stored rates are
// percents; TaxBracket.Rate is a fraction.
func taxBracketsFromRows(rows []map[string]any) ([]TaxBracket, error) {
	out := make([]TaxBracket, 0, len(rows))
	openTop := 0
	for _, row := range rows {
		label := mapString(row, "name")
		if label == "" {
			label = mapString(row, "id")
		}
		rate, ok := mapFloatOK(row, "rate")
		if !ok || row["rate"] == nil || rate < 0 || rate > 100 || math.IsNaN(rate) {
			return nil, apperr.Validation(fmt.Sprintf("tax bracket %q has an invalid rate %v (want a percent 0-100)", label, row["rate"]))
		}
		upTo := math.MaxFloat64
		if raw, present := row["up_to"]; present && raw != nil && strings.TrimSpace(fmt.Sprint(raw)) != "" {
			v, ok := mapFloatOK(row, "up_to")
			if !ok || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, apperr.Validation(fmt.Sprintf("tax bracket %q has an invalid upper bound %v", label, raw))
			}
			upTo = v
		} else {
			openTop++
		}
		out = append(out, TaxBracket{UpTo: upTo, Rate: rate / 100})
	}
	if openTop > 1 {
		return nil, apperr.Validation(fmt.Sprintf("tax bracket table has %d bands with no upper limit; only the top band may be open-ended", openTop))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpTo < out[j].UpTo })
	for i := 1; i < len(out); i++ {
		if out[i].UpTo == out[i-1].UpTo {
			return nil, apperr.Validation(fmt.Sprintf("tax bracket table has two bands with the same upper bound %v", out[i].UpTo))
		}
	}
	return out, nil
}
