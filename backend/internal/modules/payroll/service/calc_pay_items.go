package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// payItem is an approved pay item a run may put on a payslip.
type payItem struct {
	id, name, booksTo string
	earning, taxable  bool
	amount            float64
	effective         time.Time
	created           string
}

// leavingBy are the employees who left by a day.
func leavingBy(employees []map[string]any, day time.Time) []any {
	var out []any
	for _, emp := range employees {
		if left, ok := mapDate(emp, "termination_date"); ok && !left.After(day) {
			out = append(out, mapString(emp, "id"))
		}
	}
	return out
}

// duePayItems loads the approved pay items due by the end of the period, per
// employee, oldest first: what was due earlier is paid or taken first. The
// last pay of somebody who left (leaving) also takes the instalments of their
// loans that would fall due later.
func duePayItems(ctx context.Context, crudPort plugincaps.CRUDPort, tenantID, companyID string, period payrollPeriod, leaving []any) (map[string][]payItem, error) {
	out := map[string][]payItem{}
	end := period.end.Format(time.DateOnly)
	if err := readPayItems(ctx, crudPort, tenantID, companyID, map[string]any{"effective_date": map[string]any{"$lte": end}}, out,
		func(due time.Time) bool { return !due.After(period.end) }); err != nil {
		return nil, err
	}
	for start := 0; start < len(leaving); start += pagination.InternalScanBatch {
		part := leaving[start:min(start+pagination.InternalScanBatch, len(leaving))]
		if err := readPayItems(ctx, crudPort, tenantID, companyID, map[string]any{
			"effective_date": map[string]any{"$gt": end}, "source_type": types.PayItemSourceLoan, "employee_id": map[string]any{"$in": part},
		}, out, func(due time.Time) bool { return due.After(period.end) }); err != nil {
			return nil, err
		}
	}
	for _, items := range out {
		sort.SliceStable(items, func(i, j int) bool {
			a, b := items[i], items[j]
			if !a.effective.Equal(b.effective) {
				return a.effective.Before(b.effective)
			}
			if a.created != b.created {
				return a.created < b.created
			}
			return a.id < b.id
		})
	}
	return out, nil
}

// readPayItems adds the approved pay items of a filter to out.
func readPayItems(ctx context.Context, crudPort plugincaps.CRUDPort, tenantID, companyID string, filter map[string]any, out map[string][]payItem, due func(time.Time) bool) error {
	filter["company_id"], filter["status"], filter["__skip_total"] = companyID, types.PayItemApproved, true
	if tenantID != "" {
		filter["tenant_id"] = tenantID
	}
	const batch = int32(pagination.InternalScanBatch)
	for offset := int32(0); ; offset += batch {
		page, _, err := crudPort.List(ctx, types.EntityPayrollPayItem, filter, batch, offset)
		if err != nil {
			return fmt.Errorf("list pay items: %w", err)
		}
		for _, row := range page {
			effective, ok := mapDate(row, "effective_date")
			if mapString(row, "status") != types.PayItemApproved || !ok || !due(effective) {
				continue
			}
			amount, ok := mapFloatOK(row, "amount")
			if !ok || amount <= 0 {
				return fmt.Errorf("pay item %q has an invalid amount (%v)", mapString(row, "name"), row["amount"])
			}
			emp := mapString(row, "employee_id")
			out[emp] = append(out[emp], payItem{
				id: mapString(row, "id"), name: mapString(row, "name"), booksTo: mapString(row, "books_to"),
				earning: mapString(row, "kind") != types.PayItemDeduction, taxable: mapBool(row, "is_taxable"),
				amount: amount, effective: effective, created: mapString(row, "created_at"),
			})
		}
		if len(page) < int(batch) {
			break
		}
	}
	return nil
}

// itemPay is the pay items on one payslip.
type itemPay struct {
	earnings, deductions            float64
	taxable                         float64 // taxable earnings less deductions taken before tax
	costRecovered, advanceRecovered float64
	commission                      float64
	earningLines, deductionLines    []types.PayslipLineDTO
	takes                           []types.PayItemTakeDTO
	carried                         []string
}

// earningItems puts every due earning on the payslip.
func earningItems(items []payItem, decimals int) itemPay {
	var p itemPay
	for _, it := range items {
		if !it.earning {
			continue
		}
		amount := money.Round(it.amount, decimals)
		p.earnings = money.Round(p.earnings+amount, decimals)
		if it.taxable {
			p.taxable = money.Round(p.taxable+amount, decimals)
		}
		if it.booksTo == types.PayItemBooksToCommission {
			p.commission = money.Round(p.commission+amount, decimals)
		}
		p.earningLines = append(p.earningLines, types.PayslipLineDTO{Type: "earning", Name: it.name, Amount: amount, Taxable: it.taxable})
		p.takes = append(p.takes, types.PayItemTakeDTO{ID: it.id, Amount: it.amount, Full: it.amount})
	}
	return p
}

// takeDeductions takes the due deductions the pay still covers (available):
// an employee never owes the company for a payslip, so what is left of a
// deduction waits for the next run.
func (p *itemPay) takeDeductions(items []payItem, available float64, decimals int) {
	left := money.ToMinor(available, decimals)
	for _, it := range items {
		if it.earning {
			continue
		}
		full := money.Round(it.amount, decimals)
		amount := full
		if money.ToMinor(full, decimals) > left {
			amount = available
			p.carried = append(p.carried, fmt.Sprintf("%s %.*f", it.name, decimals, money.Round(full-amount, decimals)))
		}
		if money.ToMinor(amount, decimals) <= 0 {
			continue
		}
		left -= money.ToMinor(amount, decimals)
		available = money.Round(available-amount, decimals)
		p.deductions = money.Round(p.deductions+amount, decimals)
		if it.taxable {
			p.taxable = money.Round(p.taxable-amount, decimals)
		}
		switch it.booksTo {
		case types.PayItemBooksToExpense:
			p.costRecovered = money.Round(p.costRecovered+amount, decimals)
		case types.PayItemBooksToAdvance:
			p.advanceRecovered = money.Round(p.advanceRecovered+amount, decimals)
		}
		p.deductionLines = append(p.deductionLines, types.PayslipLineDTO{Type: "deduction", Name: it.name, Amount: amount, Taxable: it.taxable})
		take := types.PayItemTakeDTO{ID: it.id, Amount: it.amount, Full: it.amount}
		if amount < full {
			take.Amount = amount
		}
		p.takes = append(p.takes, take)
	}
}

func hasEarningItem(items []payItem) bool {
	for _, it := range items {
		if it.earning {
			return true
		}
	}
	return false
}

// claimPayItems puts pay items on a payslip, in the run's payslip
// transaction. An item another run took, or that was withdrawn meanwhile,
// fails the calculation. The part of a deduction the pay did not cover
// becomes an approved item of its own, due at once.
func claimPayItems(ctx context.Context, crudPort plugincaps.CRUDPort, tenantID, companyID, runID, payslipID, employeeID string, takes []types.PayItemTakeDTO) error {
	if len(takes) == 0 {
		return nil
	}
	in := make([]any, len(takes))
	byID := make(map[string]types.PayItemTakeDTO, len(takes))
	for i, take := range takes {
		in[i] = take.ID
		byID[take.ID] = take
	}
	rows, _, err := crudPort.ListForUpdate(ctx, types.EntityPayrollPayItem, map[string]any{
		"id": map[string]any{"$in": in}, "company_id": companyID, "__skip_total": true,
	}, int32(len(in)), 0)
	if err != nil {
		return err
	}
	changed := apperr.Conflict("pay items of this run changed meanwhile; cancel this run and run payroll again")
	// They follow from the payslip.
	follows := rulehooks.Settled(ctx)
	if len(rows) != len(in) {
		return changed
	}
	for _, row := range rows {
		take, ok := byID[mapString(row, "id")]
		amount, valid := mapFloatOK(row, "amount")
		if !ok || !valid || amount != take.Full || mapString(row, "status") != types.PayItemApproved || mapString(row, "employee_id") != employeeID {
			return changed
		}
		patch := map[string]any{"status": types.PayItemInRun, "paid_in_run_id": runID, "payslip_id": payslipID}
		if take.Amount < take.Full {
			patch["amount"] = take.Amount
			rest := map[string]any{
				"id": uuid.NewString(), "tenant_id": tenantID, "company_id": companyID, "employee_id": employeeID,
				"amount": money.Round(take.Full-take.Amount, 4), "status": types.PayItemApproved, "split_from_id": take.ID,
				"reason": "What the pay did not cover",
			}
			for _, key := range []string{"name", "kind", "is_taxable", "books_to", "effective_date", "approved_by", "approved_at",
				"source_type", "source_id", "source_line", "created_by_id"} {
				if v, ok := row[key]; ok && v != nil {
					rest[key] = v
				}
			}
			if _, err := createRecord(follows, crudPort, types.EntityPayrollPayItem, rest); err != nil {
				return fmt.Errorf("carry forward pay item %s: %w", take.ID, err)
			}
		}
		if _, err := updateRecord(follows, crudPort, types.EntityPayrollPayItem, row, patch); err != nil {
			return err
		}
	}
	return nil
}

// carriedSummary tells the run's notes which deductions wait for the next run.
func carriedSummary(previews []types.PayslipPreviewDTO) string {
	var parts []string
	for _, p := range previews {
		if len(p.Carried) > 0 {
			parts = append(parts, fmt.Sprintf("%s (%s)", p.EmployeeName, strings.Join(p.Carried, ", ")))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "Deductions left for the next run, because the pay did not cover them: " + strings.Join(parts, "; ")
}
