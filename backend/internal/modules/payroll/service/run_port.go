package service

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Payroll run lifecycle after calculation (submit, approve, pay, cancel,
// reverse). calc_run.go calculates the run.
//
// Payroll run statuses. processPayroll creates a run "processing" and its
// calculation moves it to "calculated" (draft payslips) or "error".
// submitPayrollRun asks for its approval through the workflow (an approval
// chain, or the approval.route rules); the decision that closes the request
// approves it or sends it back (cancelled). Approval posts the accrual
// journal and finalizes the payslips ("approved"); payPayrollRun posts each
// payment ("partially_paid" until every payslip is paid, then "paid"), and a
// payment that came back reopens its payslip. A processing, calculated or failed run may be cancelled,
// which frees its period.
const (
	runProcessing = "processing"
	runCalculated = "calculated"
	runApproved   = "approved"
	runPartlyPaid = "partially_paid"
	runPaid       = "paid"
	runError      = "error"
	runCancelled  = "cancelled"
)

// NewPayrollRunPort runs the payroll run lifecycle after calculation:
// approve, pay, cancel, reverse, remit and the bank file.
func NewPayrollRunPort(deps pluginkit.ServiceDeps) *payrollRunPort {
	p := &payrollRunPort{
		crud:        deps.CRUD,
		pool:        deps.DB,
		financePost: journalpost.DeferringPost(deps.Registry, deps.Outbox),
		authz:       pluginkit.AuthorizationFromRegistry(deps.Registry),
		audit:       deps.Audit,
		outbox:      deps.Outbox,
		txMgr:       deps.TxMgr,
		registry:    deps.Registry,
	}
	approvalchain.RegisterOutcome(approvalchain.RecordPayrollRun, p.applyApprovalOutcome)
	return p
}

type payrollRunPort struct {
	crud        plugincaps.CRUDPort
	pool        db.Pool
	financePost plugincaps.FinancePostPort
	authz       plugincaps.AuthorizationPort
	audit       audit.Writer
	outbox      events.OutboxWriter
	txMgr       db.TxManager
	registry    pluginkit.ServiceRegistry
}

// runScope checks a request's tenant/company against the caller's scope and
// fills the blanks from it.
func runScope(ctx context.Context, tenantID, companyID, runID *string) error {
	scope := tenant.FromContext(ctx)
	if scope.CompanyID != "" && *companyID != "" && *companyID != scope.CompanyID {
		return apperr.Forbidden("not authorized for payroll of the requested company")
	}
	if scope.TenantID != "" && *tenantID != "" && *tenantID != scope.TenantID {
		return apperr.Forbidden("not authorized for payroll of the requested tenant")
	}
	tenant.BackfillScope(ctx, tenantID, companyID)
	*runID = strings.TrimSpace(*runID)
	if *runID == "" {
		return apperr.Validation("payroll_run_id is required")
	}
	if *companyID == "" {
		return apperr.Validation("company_id is required")
	}
	return nil
}

func (p *payrollRunPort) inTx(ctx context.Context, fn func(context.Context) error) error {
	// Every body starts by taking a lock; what it reads after waiting for one
	// has to include what the holder committed.
	return db.WithReadCommittedTx(ctx, p.txMgr, func(txCtx context.Context, _ db.Tx) error { return fn(txCtx) })
}

// lockRun locks the run row of the company and returns it with its status.
func lockRun(ctx context.Context, crud plugincaps.CRUDPort, tenantID, companyID, runID string) (map[string]any, string, error) {
	if err := payrollCompanyLock(ctx, tenantID, companyID); err != nil {
		return nil, "", err
	}
	filters := map[string]any{"id": runID, "company_id": companyID, "__skip_total": true}
	if strings.TrimSpace(tenantID) != "" {
		filters["tenant_id"] = tenantID
	}
	runs, _, err := crud.ListForUpdate(ctx, "PayrollRun", filters, 1, 0)
	if err != nil {
		return nil, "", err
	}
	if len(runs) == 0 || conv.FirstString(runs[0], "id") != runID {
		return nil, "", apperr.NotFound("PayrollRun", runID)
	}
	return runs[0], strings.ToLower(strings.TrimSpace(conv.FirstString(runs[0], "status"))), nil
}

// payslipAmounts reads a payslip's money fields in the minor units of the
// payroll currency (decimals); a payslip whose net pay is not gross minus
// deductions and tax is inconsistent and must not be journaled.
func payslipAmounts(slip map[string]any, decimals int) (payrollAmounts, error) {
	invalid := ""
	read := func(field string) float64 {
		raw, present := slip[field]
		if !present {
			return 0
		}
		amount, valid := conv.AsFloat64(raw)
		if (!valid || amount < 0) && invalid == "" {
			invalid = field
		}
		return amount
	}
	a := payrollAmounts{decimals: decimals}
	a.gross = read("gross_pay")
	a.deductions = read("total_deductions")
	a.tax = read("tax_amount")
	a.net = read("net_pay")
	a.benefits = read("benefit_deduction_pre_tax") + read("benefit_deduction_post_tax")
	a.employer = read("employer_benefit_contribution")
	a.contributions = read("employer_contributions")
	a.costRecovered = read("cost_recovered")
	a.advanceRecovered = read("advance_recovered")
	a.commission = read("commission_pay")
	if invalid != "" {
		return payrollAmounts{}, apperr.Validation("payslip " + conv.FirstString(slip, "id") + " has invalid " + invalid)
	}
	if _, valid := conv.AsFloat64(a.benefits); !valid {
		return payrollAmounts{}, apperr.Validation("payslip " + conv.FirstString(slip, "id") + " has invalid benefit deductions")
	}
	a = a.rounded()
	if money.ToMinor(a.gross, decimals) != money.ToMinor(a.net+a.deductions+a.tax, decimals) {
		return a, apperr.Validation("payslip " + conv.FirstString(slip, "id") + " net pay does not equal gross minus deductions and tax")
	}
	if a.benefits < 0 || a.employer < 0 || a.contributions < 0 || money.ToMinor(a.benefits, decimals) > money.ToMinor(a.deductions, decimals) {
		return a, apperr.Validation("payslip " + conv.FirstString(slip, "id") + " has benefit contributions that do not fit its deductions")
	}
	if money.ToMinor(a.commission, decimals) > money.ToMinor(a.gross, decimals) {
		return a, apperr.Validation("payslip " + conv.FirstString(slip, "id") + " pays more commission than its gross pay")
	}
	if money.ToMinor(a.withheld(), decimals) < 0 {
		return a, apperr.Validation("payslip " + conv.FirstString(slip, "id") + " takes back more pay than its deductions")
	}
	return a, nil
}

// payrollAmounts are a payslip's (or a run's) money. benefits is the employee
// benefit contributions withheld, part of deductions; employer is the
// employer's benefit contribution and contributions its statutory
// contributions, costs on top of gross. costRecovered and advanceRecovered
// are the deductions that lower payroll cost and that repay what employees
// owe the company, part of deductions. commission is the part of gross that was
// booked as a cost when the commission was approved. decimals are the payroll
// currency's.
type payrollAmounts struct {
	gross, deductions, tax, net       float64
	benefits, employer, contributions float64
	costRecovered, advanceRecovered   float64
	commission                        float64
	decimals                          int
}

// withheld is what the deductions leave owed to others, benefit providers
// aside.
func (t payrollAmounts) withheld() float64 {
	return money.Round(t.deductions-t.benefits-t.costRecovered-t.advanceRecovered, t.decimals)
}

// rounded is the amounts in whole minor units of the payroll currency.
func (t payrollAmounts) rounded() payrollAmounts {
	d := t.decimals
	return payrollAmounts{
		gross: money.Round(t.gross, d), deductions: money.Round(t.deductions, d),
		tax: money.Round(t.tax, d), net: money.Round(t.net, d),
		benefits: money.Round(t.benefits, d), employer: money.Round(t.employer, d),
		contributions: money.Round(t.contributions, d),
		costRecovered: money.Round(t.costRecovered, d), advanceRecovered: money.Round(t.advanceRecovered, d),
		commission: money.Round(t.commission, d),
		decimals:   d,
	}
}

// plus adds a payslip's amounts to the totals.
func (t payrollAmounts) plus(a payrollAmounts) payrollAmounts {
	return payrollAmounts{
		gross: t.gross + a.gross, deductions: t.deductions + a.deductions, tax: t.tax + a.tax,
		net: t.net + a.net, benefits: t.benefits + a.benefits, employer: t.employer + a.employer,
		contributions: t.contributions + a.contributions,
		costRecovered: t.costRecovered + a.costRecovered, advanceRecovered: t.advanceRecovered + a.advanceRecovered,
		commission: t.commission + a.commission,
		decimals:   t.decimals,
	}
}

// runDecimals are the decimals of a payroll run's currency (the company base
// currency, set when the run was created).
func runDecimals(run map[string]any) int {
	return money.Decimals(conv.FirstString(run, "currency"))
}

// runPayslips lists (and locks) a run's payslips.
func runPayslips(ctx context.Context, crud plugincaps.CRUDPort, companyID, runID string) ([]map[string]any, error) {
	return listPayslipsPaged(ctx, crud, map[string]any{
		"payroll_run_id": runID,
		"company_id":     companyID,
		"__skip_total":   true,
	})
}

// accrualLines is the approval journal: Dr salaries (gross, less penalties, pay
// taken back and commission), the commission owed since it was approved,
// employer benefit cost and employer statutory contributions; Cr tax withheld, other deductions withheld, what employees
// repaid of their advances, benefit contributions owed to the providers
// (employee and employer share), employer contributions owed to the authority
// and net pay owed to employees. Balanced because every payslip's gross is its
// net plus deductions plus tax. costs splits the three costs by cost center;
// they add up to the totals.
func accrualLines(t payrollAmounts, costs []departmentCost) []plugincaps.JournalLine {
	var lines []plugincaps.JournalLine
	add := func(account string, debit, credit float64, description string) {
		if debit > 0 || credit > 0 {
			lines = append(lines, plugincaps.JournalLine{AccountID: account, Debit: debit, Credit: credit, Description: description})
		}
	}
	for _, cost := range []struct {
		account, description string
		of                   func(payrollAmounts) float64
	}{
		{"payroll_expense", "Gross payroll", func(a payrollAmounts) float64 { return a.gross - a.costRecovered - a.commission }},
		{"benefits_expense", "Employer benefit contributions", func(a payrollAmounts) float64 { return a.employer }},
		{"employer_contributions_expense", "Employer statutory contributions", func(a payrollAmounts) float64 { return a.contributions }},
	} {
		for _, c := range costs {
			// A penalty taken out of commission lowers salaries below nothing.
			if amount := money.Round(cost.of(c.amounts), t.decimals); amount != 0 {
				lines = append(lines, plugincaps.JournalLine{AccountID: cost.account, Debit: max(amount, 0), Credit: max(-amount, 0), Description: cost.description,
					CostSource: plugincaps.CostSource{DepartmentID: c.departmentID}})
			}
		}
	}
	add("commissions_payable", t.commission, 0, "Commission paid with payroll")
	add("payroll_tax_payable", 0, t.tax, "Payroll tax withheld")
	add("payroll_deductions_payable", 0, t.withheld(), "Payroll deductions withheld")
	add("employee_advances_receivable", 0, t.advanceRecovered, "Advances and loans repaid from pay")
	add("benefits_payable", 0, money.Round(t.benefits+t.employer, t.decimals), "Benefit contributions owed to providers")
	add("employer_contributions_payable", 0, t.contributions, "Employer contributions owed")
	add("payroll_payable", 0, t.net, "Net pay owed to employees")
	return lines
}

func (p *payrollRunPort) postJournal(ctx context.Context, entry plugincaps.JournalEntryRequest, label string) (string, error) {
	finance := p.financePost
	posted, err := finance.PostJournalEntry(ctx, entry)
	if err != nil {
		return "", fmt.Errorf("post %s: %w", label, err)
	}
	if posted.Deferred {
		// Finance is off for the tenant: its journal request ledger posts the
		// entry, under the same dedupe key, once it is on.
		return "", nil
	}
	if !posted.Posted || posted.EntryID == "" {
		return "", apperr.Validation(label + " was not posted: " + strings.Join(posted.ValidationErrors, "; "))
	}
	return posted.EntryID, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func dateOnly(v any) string {
	switch t := v.(type) {
	case time.Time:
		return t.Format("2006-01-02")
	case string:
		if len(t) >= 10 {
			return t[:10]
		}
		return t
	}
	return ""
}

// allRows reads every row a filter matches, a page at a time, through list
// (or its locking twin).
func allRows(ctx context.Context, list func(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error), entity string, filter map[string]any) ([]map[string]any, error) {
	const batch = int32(pagination.InternalScanBatch)
	filter["__skip_total"] = true
	var out []map[string]any
	for offset := int32(0); ; offset += batch {
		page, _, err := list(ctx, entity, maps.Clone(filter), batch, offset)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if len(page) < int(batch) {
			return out, nil
		}
	}
}

func listPayslipsPaged(
	ctx context.Context,
	crud plugincaps.CRUDPort,
	filters map[string]any,
) ([]map[string]any, error) {
	batch := int32(pagination.InternalScanBatch)
	var all []map[string]any
	var offset int32
	for {
		page, _, err := crud.ListForUpdate(ctx, "Payslip", filters, batch, offset)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) < int(batch) {
			break
		}
		offset += batch
	}
	return all, nil
}
