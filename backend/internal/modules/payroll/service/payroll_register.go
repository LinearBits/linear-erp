package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	types "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxRegisterDays = 366

// registerSlip is a stored payslip with who it pays and its run.
type registerSlip struct {
	id      string
	row     types.PayrollRegisterEmployee
	amounts payrollAmounts
	taxable float64
	run     types.PayrollRegisterRun
	// what the run says its payslips add up to
	runTotals payrollAmounts
}

// The payslips of one run, or the issued ones whose period ends in the range.
//
//nolint:gosec // G101: SQL WHERE predicate constant, not credentials.
const registerSlipWhere = `p.tenant_id = $1::uuid AND p.company_id = $2 AND p.deleted_at IS NULL
	AND CASE WHEN $3 <> '' THEN p.payroll_run_id = $3 AND p.status <> 'cancelled'
		ELSE p.status IN ('finalized', 'paid') AND p.period_end BETWEEN $4::date AND $5::date END`

const registerSlipsSQL = `
SELECT p.id, p.employee_id, COALESCE(NULLIF(e.full_name, ''), p.employee_name, ''), COALESCE(e.employee_number, ''),
	COALESCE(btrim(e.tax_id), ''), COALESCE(btrim(e.social_security_number), ''), COALESCE(e.nationality, ''), e.hire_date, e.termination_date,
	COALESCE(p.currency, r.currency, ''), p.gross_pay::float8, p.taxable_pay::float8, p.tax_amount::float8, p.total_deductions::float8, p.net_pay::float8,
	p.benefit_deduction_pre_tax::float8 + p.benefit_deduction_post_tax::float8, p.employer_benefit_contribution::float8,
	p.employer_contributions::float8, p.cost_recovered::float8, p.advance_recovered::float8,
	r.id, COALESCE(r.run_number, ''), r.run_type, r.status, r.period_start, r.period_end, r.pay_date,
	r.total_gross::float8, r.total_deductions::float8, r.total_tax::float8, r.total_net::float8,
	r.total_employer_benefits::float8, r.total_employer_contributions::float8
FROM payslips p
JOIN payroll_runs r ON r.id = p.payroll_run_id AND r.tenant_id = p.tenant_id AND r.company_id = p.company_id
JOIN employees e ON e.id = p.employee_id AND e.tenant_id = p.tenant_id AND e.company_id = p.company_id
WHERE ` + registerSlipWhere + `
ORDER BY 3, p.employee_id, p.period_end, p.id`

const registerLinesSQL = `
SELECT p.id, l.line_type, COALESCE(l.salary_component_id, ''), COALESCE(c.name, l.name), COALESCE(c.statutory_code, ''), SUM(l.amount)::float8
FROM payslip_lines l
JOIN payslips p ON p.id = l.payslip_id AND p.tenant_id = l.tenant_id AND p.company_id = l.company_id
LEFT JOIN salary_components c ON c.id = l.salary_component_id AND c.tenant_id = l.tenant_id AND c.company_id = l.company_id
WHERE ` + registerSlipWhere + ` AND l.line_type <> 'tax'
GROUP BY 1, 2, 3, 4, 5`

// registerParts are the columns of the lines that no component stands behind,
// in the order the register lists its columns.
var registerParts = []struct{ lineType, label, kind string }{
	{"base", "Base pay", types.RegisterPay},
	{"earning", "Other earnings", types.RegisterPay},
	{"unpaid_leave_refund", "Leave refunded", types.RegisterPay},
	{"unpaid_leave", "Unpaid days and lateness", types.RegisterPayCut},
	{"deduction", "Other deductions", types.RegisterDeduction},
	{"benefit_pre_tax", "Benefits (pre-tax)", types.RegisterDeduction},
	{"benefit_post_tax", "Benefits", types.RegisterDeduction},
	{"employer_contribution", "Other employer contributions", types.RegisterEmployer},
	{"employer_benefit", "Employer benefit contribution", types.RegisterEmployer},
}

// GetPayrollRegister lists what every employee was paid in a stretch of
// periods with their tax and insurance numbers and a column per salary
// component: the figures behind the monthly tax and social insurance returns.
// Everything comes from the stored payslips, and is checked against their runs.
func (s *Service) GetPayrollRegister(ctx context.Context, req types.PayrollRegisterRequest) (*types.PayrollRegister, error) {
	authz := pluginkit.AuthorizationFromRegistry(s.deps.Registry)
	if err := authz.CheckPermission(ctx, "employeecompensation", plugincaps.ActionView); err != nil {
		return nil, err
	}
	if plugincaps.SeesPartOfCompany(ctx, authz, "payrollrun") {
		return nil, apperr.Forbidden("The payroll register covers the whole company, and your role covers only part of it.")
	}
	req.PayrollRunID = strings.TrimSpace(req.PayrollRunID)
	if err := checkRegisterPeriod(req); err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	currency, err := s.companyCurrency(ctx, scope.CompanyID)
	if err != nil {
		return nil, err
	}
	var from, to any
	if req.PayrollRunID == "" {
		from, to = req.PeriodFrom, req.PeriodTo
	}
	args := []any{scope.TenantID, scope.CompanyID, req.PayrollRunID, from, to}
	var slips []registerSlip
	lines := registerLines{}
	// One transaction: a run approved between the two reads would have its
	// lines and not its payslips.
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		q := db.Querier(txCtx, s.deps.DB)
		if slips, err = readRegisterSlips(txCtx, q, args); err != nil {
			return err
		}
		clear(lines)
		return lines.read(txCtx, q, args)
	})
	if err != nil {
		return nil, err
	}
	out := buildRegister(slips, lines, currency)
	out.PeriodFrom, out.PeriodTo = req.PeriodFrom, req.PeriodTo
	if req.PayrollRunID != "" && len(out.Runs) > 0 {
		out.PeriodFrom, out.PeriodTo = out.Runs[0].PeriodStart, out.Runs[0].PeriodEnd
	}
	return out, nil
}

func checkRegisterPeriod(req types.PayrollRegisterRequest) error {
	if req.PayrollRunID != "" {
		return nil
	}
	from, fromErr := time.Parse(time.DateOnly, req.PeriodFrom)
	to, toErr := time.Parse(time.DateOnly, req.PeriodTo)
	switch {
	case fromErr != nil || toErr != nil:
		return apperr.Validation("period_from and period_to must be YYYY-MM-DD dates")
	case to.Before(from):
		return apperr.Validation("period_to is before period_from")
	case to.Sub(from) > maxRegisterDays*24*time.Hour:
		return apperr.Validation("a payroll register covers at most a year")
	}
	return nil
}

func readRegisterSlips(ctx context.Context, q db.DBTX, args []any) ([]registerSlip, error) {
	rows, err := q.Query(ctx, registerSlipsSQL, args...)
	if err != nil {
		return nil, fmt.Errorf("read register payslips: %w", err)
	}
	day := func(d *time.Time) string {
		if d == nil {
			return ""
		}
		return d.Format(time.DateOnly)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (registerSlip, error) {
		var s registerSlip
		var currency string
		var hired, left, start, end, pay *time.Time
		e, a, r, t := &s.row, &s.amounts, &s.run, &s.runTotals
		err := row.Scan(&s.id, &e.EmployeeID, &e.EmployeeName, &e.EmployeeNumber, &e.TaxID, &e.SocialSecurityNumber, &e.Nationality, &hired, &left,
			&currency, &a.gross, &s.taxable, &a.tax, &a.deductions, &a.net, &a.benefits, &a.employer, &a.contributions, &a.costRecovered, &a.advanceRecovered,
			&r.ID, &r.RunNumber, &r.RunType, &r.Status, &start, &end, &pay,
			&t.gross, &t.deductions, &t.tax, &t.net, &t.employer, &t.contributions)
		e.HireDate, e.LastDay = day(hired), day(left)
		r.PeriodStart, r.PeriodEnd, r.PayDate = day(start), day(end), day(pay)
		a.decimals = money.Decimals(currency)
		t.decimals = a.decimals
		s.amounts, s.runTotals = a.rounded(), t.rounded()
		return s, err
	})
}

// registerLines are the lines of each payslip, by column.
type registerLines map[string][]registerLine

type registerLine struct {
	column types.PayrollRegisterColumn
	rank   int
	amount float64
}

func (l registerLines) read(ctx context.Context, q db.DBTX, args []any) error {
	rows, err := q.Query(ctx, registerLinesSQL, args...)
	if err != nil {
		return fmt.Errorf("read register payslip lines: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var slip, lineType, component, name, code string
		var amount float64
		if err := rows.Scan(&slip, &lineType, &component, &name, &code, &amount); err != nil {
			return fmt.Errorf("read register payslip lines: %w", err)
		}
		l[slip] = append(l[slip], newRegisterLine(lineType, component, name, code, amount))
	}
	return rows.Err()
}

func newRegisterLine(lineType, component, name, code string, amount float64) registerLine {
	rank := slices.IndexFunc(registerParts, func(p struct{ lineType, label, kind string }) bool { return p.lineType == lineType })
	line := registerLine{rank: rank, amount: amount, column: types.PayrollRegisterColumn{Key: lineType, Label: name, Kind: types.RegisterPay}}
	if rank >= 0 {
		line.column.Label, line.column.Kind = registerParts[rank].label, registerParts[rank].kind
	}
	if component != "" {
		// A component whose type was changed since has a column for each.
		line.column.Key, line.column.Label = lineType+":"+component, name
		line.column.ComponentID, line.column.StatutoryCode = component, code
	}
	return line
}

func buildRegister(slips []registerSlip, lines registerLines, currency string) *types.PayrollRegister {
	d := money.Decimals(currency)
	out := &types.PayrollRegister{
		Currency: currency, Columns: []types.PayrollRegisterColumn{}, Employees: []types.PayrollRegisterEmployee{},
		Statutory: []types.PayrollRegisterScheme{}, Runs: []types.PayrollRegisterRun{}, Differences: []string{},
	}
	columns := map[string]*registerLine{}
	schemes := map[string]*types.PayrollRegisterScheme{}
	runs := map[string]*registerRunCheck{}
	all := payrollAmounts{decimals: d}
	for _, slip := range slips {
		if n := len(out.Employees); n == 0 || out.Employees[n-1].EmployeeID != slip.row.EmployeeID {
			slip.row.Amounts = map[string]float64{}
			out.Employees = append(out.Employees, slip.row)
		}
		e := &out.Employees[len(out.Employees)-1]
		totals := types.PayTotals{
			Gross: slip.amounts.gross, Taxable: money.Round(slip.taxable, d), Tax: slip.amounts.tax, Deductions: slip.amounts.deductions, Net: slip.amounts.net,
			EmployerContributions: money.Round(slip.amounts.contributions+slip.amounts.employer, d),
		}
		e.Payslips++
		e.Totals = sumPayTotals(e.Totals, totals, d)
		out.Totals = sumPayTotals(out.Totals, totals, d)
		all = all.plus(slip.amounts)

		kinds := map[string]float64{}
		for _, line := range lines[slip.id] {
			amount := money.Round(line.amount, d)
			kinds[line.column.Kind] += amount
			key := line.column.Key
			e.Amounts[key] = money.Round(e.Amounts[key]+amount, d)
			if columns[key] == nil {
				columns[key] = &line
			}
			columns[key].column.Total = money.Round(columns[key].column.Total+amount, d)
			addToScheme(schemes, line.column, amount, d)
			if line.column.StatutoryCode != "" && amount > 0 && e.SocialSecurityNumber == "" {
				e.Missing = appendOnce(e.Missing, "social_security_number")
			}
		}
		if totals.Tax > 0 && e.TaxID == "" {
			e.Missing = appendOnce(e.Missing, "tax_id")
		}
		if !linesAgree(kinds, totals, d) {
			out.Differences = append(out.Differences, fmt.Sprintf("The payslip of %s in %s has no full breakdown: its lines do not add up to its totals.", e.EmployeeName, slip.run.RunNumber))
		}
		run := runs[slip.run.ID]
		if run == nil {
			run = &registerRunCheck{run: slip.run, says: slip.runTotals, sum: payrollAmounts{decimals: d}}
			runs[slip.run.ID] = run
		}
		run.sum = run.sum.plus(slip.amounts)
	}
	out.Owed = runLiabilities(all.rounded())
	for _, line := range columns {
		out.Columns = append(out.Columns, line.column)
	}
	slices.SortFunc(out.Columns, func(a, b types.PayrollRegisterColumn) int {
		return cmp.Or(
			cmp.Compare(columns[a.Key].rank, columns[b.Key].rank),
			// Within a part its components come first, "Other ..." last.
			cmp.Compare(min(len(b.ComponentID), 1), min(len(a.ComponentID), 1)),
			strings.Compare(a.Label, b.Label), strings.Compare(a.Key, b.Key))
	})
	for _, code := range types.StatutoryCodes {
		if scheme := schemes[code]; scheme != nil {
			out.Statutory = append(out.Statutory, *scheme)
		}
	}
	for _, run := range runs {
		out.Runs = append(out.Runs, run.run)
		if diff := run.difference(); diff != "" {
			out.Differences = append(out.Differences, diff)
		}
	}
	slices.SortFunc(out.Runs, func(a, b types.PayrollRegisterRun) int {
		return cmp.Or(strings.Compare(a.PeriodEnd, b.PeriodEnd), strings.Compare(a.RunNumber, b.RunNumber))
	})
	slices.Sort(out.Differences)
	return out
}

func addToScheme(schemes map[string]*types.PayrollRegisterScheme, column types.PayrollRegisterColumn, amount float64, decimals int) {
	if column.StatutoryCode == "" {
		return
	}
	scheme := schemes[column.StatutoryCode]
	if scheme == nil {
		scheme = &types.PayrollRegisterScheme{Code: column.StatutoryCode}
		schemes[column.StatutoryCode] = scheme
	}
	switch column.Kind {
	case types.RegisterDeduction:
		scheme.Employee = money.Round(scheme.Employee+amount, decimals)
	case types.RegisterEmployer:
		scheme.Employer = money.Round(scheme.Employer+amount, decimals)
	}
}

// linesAgree checks a payslip's lines against its totals.
func linesAgree(kinds map[string]float64, totals types.PayTotals, decimals int) bool {
	same := func(a, b float64) bool { return money.ToMinor(a, decimals) == money.ToMinor(b, decimals) }
	return same(kinds[types.RegisterPay]-kinds[types.RegisterPayCut], totals.Gross) &&
		same(kinds[types.RegisterDeduction], totals.Deductions) &&
		same(kinds[types.RegisterEmployer], totals.EmployerContributions)
}

func sumPayTotals(a, b types.PayTotals, decimals int) types.PayTotals {
	return types.PayTotals{
		Gross: money.Round(a.Gross+b.Gross, decimals), Taxable: money.Round(a.Taxable+b.Taxable, decimals), Tax: money.Round(a.Tax+b.Tax, decimals),
		Deductions: money.Round(a.Deductions+b.Deductions, decimals), Net: money.Round(a.Net+b.Net, decimals),
		EmployerContributions: money.Round(a.EmployerContributions+b.EmployerContributions, decimals),
	}
}

func appendOnce(list []string, value string) []string {
	if slices.Contains(list, value) {
		return list
	}
	return append(list, value)
}

// registerRunCheck compares a run's own totals with the payslips listed for it.
type registerRunCheck struct {
	run       types.PayrollRegisterRun
	says, sum payrollAmounts
}

func (c registerRunCheck) difference() string {
	sum, d := c.sum.rounded(), c.sum.decimals
	for _, f := range []struct {
		name       string
		says, have float64
	}{
		{"gross pay", c.says.gross, sum.gross}, {"tax", c.says.tax, sum.tax}, {"deductions", c.says.deductions, sum.deductions}, {"net pay", c.says.net, sum.net},
		{"employer contributions", c.says.employer + c.says.contributions, sum.employer + sum.contributions},
	} {
		if money.ToMinor(f.says, d) != money.ToMinor(f.have, d) {
			return fmt.Sprintf("%s says %s of %.*f, and its payslips add up to %.*f.", c.run.RunNumber, f.name, d, f.says, d, f.have)
		}
	}
	return ""
}
