package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Payslips an employee is shown: approved (finalized) or paid; a draft of a
// run not yet approved may still change.
var issuedPayslipStatuses = []any{"finalized", "paid"}

// GetMyPayslips returns the caller's own issued payslips of a year (the
// current one when blank), newest first, each with its lines, and the
// year's totals.
func (s *Service) GetMyPayslips(ctx context.Context, req types.MyPayslipsRequest) (*types.MyPayslipsResponse, error) {
	employeeID, err := s.ownEmployeeID(ctx)
	if err != nil {
		return nil, err
	}
	year := req.Year
	if year == 0 {
		year = companyday.Today(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID, time.Now()).Year()
	}
	if year < 2000 || year > 2100 {
		return nil, apperr.Validation("year must be a calendar year")
	}
	slips, err := s.yearPayslips(ctx, year, employeeID)
	if err != nil {
		return nil, err
	}
	lines, err := s.payslipLines(ctx, slips)
	if err != nil {
		return nil, err
	}
	out := &types.MyPayslipsResponse{Year: year, Payslips: []types.MyPayslip{}}
	for _, row := range slips {
		p := toPayslipSummary(row)
		out.YearToDate = addPayslipTotals(out.YearToDate, p)
		out.Payslips = append(out.Payslips, types.MyPayslip{PayslipSummary: p, Lines: lines[p.ID]})
	}
	return out, nil
}

// GetPayrollYearSummary totals each employee's issued payslips of a year:
// what payroll staff need for year-end statements.
func (s *Service) GetPayrollYearSummary(ctx context.Context, req types.PayrollYearSummaryRequest) (*types.PayrollYearSummaryResponse, error) {
	authz := pluginkit.AuthorizationFromRegistry(s.deps.Registry)
	if err := authz.CheckPermission(ctx, "employeecompensation", plugincaps.ActionView); err != nil {
		return nil, err
	}
	if plugincaps.SeesPartOfCompany(ctx, authz, "payrollrun") {
		return nil, apperr.Forbidden("The payroll year summary covers the whole company, and your role covers only part of it.")
	}
	if req.Year < 2000 || req.Year > 2100 {
		return nil, apperr.Validation("year must be a calendar year")
	}
	slips, err := s.yearPayslips(ctx, req.Year, "")
	if err != nil {
		return nil, err
	}
	byEmployee := map[string]*types.EmployeeYearTotals{}
	out := &types.PayrollYearSummaryResponse{Year: req.Year, Employees: []types.EmployeeYearTotals{}}
	for _, row := range slips {
		p := toPayslipSummary(row)
		e := byEmployee[p.EmployeeID]
		if e == nil {
			e = &types.EmployeeYearTotals{EmployeeID: p.EmployeeID, EmployeeName: p.EmployeeName}
			byEmployee[p.EmployeeID] = e
		}
		e.Payslips++
		e.Totals = addPayslipTotals(e.Totals, p)
		out.Totals = addPayslipTotals(out.Totals, p)
	}
	for _, e := range byEmployee {
		out.Employees = append(out.Employees, *e)
	}
	sort.Slice(out.Employees, func(i, j int) bool { return out.Employees[i].EmployeeName < out.Employees[j].EmployeeName })
	return out, nil
}

// yearPayslips lists the company's issued payslips whose period ends in the
// year (one employee's when employeeID is set), newest first.
func (s *Service) yearPayslips(ctx context.Context, year int, employeeID string) ([]map[string]any, error) {
	scope := tenant.FromContext(ctx)
	filter := map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"status":       map[string]any{"$in": issuedPayslipStatuses},
		"period_end":   map[string]any{"$gte": fmt.Sprintf("%d-01-01", year), "$lte": fmt.Sprintf("%d-12-31", year)},
		"__skip_total": true,
	}
	if employeeID != "" {
		filter["employee_id"] = employeeID
	}
	crudPort := s.deps.CRUD
	batch := int32(pagination.InternalScanBatch)
	var out []map[string]any
	for offset := int32(0); ; offset += batch {
		page, _, err := crudPort.List(ctx, "Payslip", filter, batch, offset)
		if err != nil {
			return nil, err
		}
		for _, row := range page {
			end, ok := mapDate(row, "period_end")
			status := strings.ToLower(mapString(row, "status"))
			if !ok || end.Year() != year || (status != "finalized" && status != "paid") || (employeeID != "" && mapString(row, "employee_id") != employeeID) {
				continue
			}
			out = append(out, row)
		}
		if len(page) < int(batch) {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool { return payrollDate(out[i], "period_end") > payrollDate(out[j], "period_end") })
	return out, nil
}

// payslipLines loads the lines of the payslips, in their order.
func (s *Service) payslipLines(ctx context.Context, slips []map[string]any) (map[string][]types.PayslipLineDTO, error) {
	out := map[string][]types.PayslipLineDTO{}
	crudPort := s.deps.CRUD
	const chunk = 100
	for start := 0; start < len(slips); start += chunk {
		part := slips[start:min(start+chunk, len(slips))]
		ids := make([]any, len(part))
		decimals := make(map[string]int, len(part))
		for i, row := range part {
			ids[i] = mapString(row, "id")
			decimals[mapString(row, "id")] = money.Decimals(mapString(row, "currency"))
		}
		// Paged: the repository caps one page, and a year of weekly payslips
		// with many components has more lines than that.
		filter := map[string]any{"payslip_id": map[string]any{"$in": ids}, "__skip_total": true}
		batch := int32(pagination.InternalScanBatch)
		var rows []map[string]any
		for offset := int32(0); ; offset += batch {
			page, _, err := crudPort.List(ctx, "PayslipLine", filter, batch, offset)
			if err != nil {
				return nil, err
			}
			rows = append(rows, page...)
			if len(page) < int(batch) {
				break
			}
		}
		sort.SliceStable(rows, func(i, j int) bool {
			return conv.ToFloat64(rows[i]["sort_order"]) < conv.ToFloat64(rows[j]["sort_order"])
		})
		for _, l := range rows {
			id := mapString(l, "payslip_id")
			out[id] = append(out[id], types.PayslipLineDTO{
				Type: mapString(l, "line_type"), ComponentID: mapString(l, "salary_component_id"), Name: mapString(l, "name"),
				Amount: money.Round(conv.ToFloat64(l["amount"]), decimals[id]), Taxable: mapBool(l, "is_taxable"),
			})
		}
	}
	return out, nil
}

// toPayslipSummary reads a payslip's totals in the minor units of its
// currency.
func toPayslipSummary(row map[string]any) types.PayslipSummary {
	d := money.Decimals(mapString(row, "currency"))
	amount := func(key string) float64 { return money.Round(conv.ToFloat64(row[key]), d) }
	return types.PayslipSummary{
		ID: mapString(row, "id"), PayrollRunID: mapString(row, "payroll_run_id"),
		EmployeeID: mapString(row, "employee_id"), EmployeeName: mapString(row, "employee_name"),
		PeriodStart: payrollDate(row, "period_start"), PeriodEnd: payrollDate(row, "period_end"),
		Status: mapString(row, "status"), Currency: mapString(row, "currency"),
		Totals: types.PayTotals{
			Gross: amount("gross_pay"), Taxable: amount("taxable_pay"), Tax: amount("tax_amount"),
			Deductions: amount("total_deductions"), Net: amount("net_pay"),
			EmployerContributions: money.Round(amount("employer_contributions")+amount("employer_benefit_contribution"), d),
		},
	}
}

// addPayslipTotals adds a payslip to running totals, in the minor units of
// its currency (payroll is in the company base currency).
func addPayslipTotals(t types.PayTotals, p types.PayslipSummary) types.PayTotals {
	d := money.Decimals(p.Currency)
	return types.PayTotals{
		Gross:                 money.Round(t.Gross+p.Totals.Gross, d),
		Taxable:               money.Round(t.Taxable+p.Totals.Taxable, d),
		Tax:                   money.Round(t.Tax+p.Totals.Tax, d),
		Deductions:            money.Round(t.Deductions+p.Totals.Deductions, d),
		Net:                   money.Round(t.Net+p.Totals.Net, d),
		EmployerContributions: money.Round(t.EmployerContributions+p.Totals.EmployerContributions, d),
	}
}
