package service

import (
	"context"
	"fmt"
	"sort"
	"strings"

	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

// PayrollBankFile lists what the bank pays each employee of an approved (or
// paid) run: net pay to the employee's bank account. Employees without a bank
// account are listed apart, to be paid another way.
func (p *payrollRunPort) PayrollBankFile(ctx context.Context, req payrolltypes.PayrollBankFileRequest) (payrolltypes.PayrollBankFile, error) {
	if err := runScope(ctx, &req.TenantID, &req.CompanyID, &req.PayrollRunID); err != nil {
		return payrolltypes.PayrollBankFile{}, err
	}
	crud := p.crud
	run, err := crud.Get(ctx, "PayrollRun", req.PayrollRunID)
	if err != nil {
		return payrolltypes.PayrollBankFile{}, err
	}
	if run == nil || conv.FirstString(run, "company_id") != req.CompanyID {
		return payrolltypes.PayrollBankFile{}, apperr.NotFound("PayrollRun", req.PayrollRunID)
	}
	status := strings.ToLower(conv.FirstString(run, "status"))
	if status != runApproved && status != runPaid {
		return payrolltypes.PayrollBankFile{}, apperr.Validation(fmt.Sprintf("payroll run status %q has no bank file; approve the run first", status))
	}
	slips, err := listPayslipsPaged(ctx, crud, map[string]any{
		"payroll_run_id": req.PayrollRunID, "company_id": req.CompanyID, "__skip_total": true,
	})
	if err != nil {
		return payrolltypes.PayrollBankFile{}, err
	}
	out := payrolltypes.PayrollBankFile{
		RunNumber: conv.FirstString(run, "run_number"), PayDate: dateOnly(run["pay_date"]),
		Currency:  conv.FirstString(run, "currency"),
		Transfers: []payrolltypes.PayrollBankTransfer{}, WithoutAccount: []payrolltypes.PayrollBankTransfer{},
	}
	decimals := runDecimals(run)
	runNet, ok := conv.AsFloat64(run["total_net"])
	expected, validTotal := money.ToMinorChecked(runNet, decimals)
	if !ok || !validTotal || expected < 0 {
		return payrolltypes.PayrollBankFile{}, apperr.Validation("payroll run has invalid total_net")
	}
	var total int64
	payableStatus := "finalized"
	if status == runPaid {
		payableStatus = "paid"
	}
	payees := make([]payrolltypes.PayrollBankTransfer, 0, len(slips))
	employeeIDs := make([]any, 0, len(slips))
	seen := make(map[string]bool, len(slips))
	for _, slip := range slips {
		if strings.ToLower(conv.FirstString(slip, "status")) != payableStatus {
			continue
		}
		net, ok := conv.AsFloat64(slip["net_pay"])
		amount, validAmount := money.ToMinorChecked(net, decimals)
		if !ok || !validAmount || net < 0 {
			return payrolltypes.PayrollBankFile{}, apperr.Validation("payslip " + conv.FirstString(slip, "id") + " has invalid net pay")
		}
		if amount > expected-total {
			return payrolltypes.PayrollBankFile{}, apperr.Conflict("bank file net pay does not match the payroll run")
		}
		total += amount
		if amount == 0 {
			continue
		}
		employeeID := conv.FirstString(slip, "employee_id")
		if employeeID == "" {
			return payrolltypes.PayrollBankFile{}, apperr.Validation("payslip " + conv.FirstString(slip, "id") + " has no employee")
		}
		if employeeID != "" && !seen[employeeID] {
			seen[employeeID] = true
			employeeIDs = append(employeeIDs, employeeID)
		}
		payees = append(payees, payrolltypes.PayrollBankTransfer{
			EmployeeID: employeeID, EmployeeName: conv.FirstString(slip, "employee_name"), Amount: money.Round(net, decimals),
			Reference: strings.TrimSpace(out.RunNumber + " " + conv.FirstString(slip, "period_end")),
		})
	}
	if total != expected {
		return payrolltypes.PayrollBankFile{}, apperr.Conflict("bank file net pay does not match the payroll run")
	}
	type bankDetails struct{ name, account string }
	accounts := make(map[string]bankDetails, len(employeeIDs))
	const batch = pagination.InternalScanBatch
	for start := 0; start < len(employeeIDs); start += batch {
		part := employeeIDs[start:min(start+batch, len(employeeIDs))]
		// Archived too: a leaver is archived, and the run pays their last
		// salary to their account all the same.
		employees, _, err := crud.List(ctx, "Employee", map[string]any{
			"id": map[string]any{"$in": part}, "tenant_id": req.TenantID, "company_id": req.CompanyID,
			"include_archived": true, "__skip_total": true,
		}, int32(len(part)), 0)
		if err != nil {
			return payrolltypes.PayrollBankFile{}, err
		}
		for _, emp := range employees {
			accounts[conv.FirstString(emp, "id")] = bankDetails{
				name: conv.FirstString(emp, "bank_name"), account: strings.TrimSpace(conv.FirstString(emp, "bank_account_number")),
			}
		}
	}
	for _, row := range payees {
		bank := accounts[row.EmployeeID]
		row.BankName, row.BankAccount = bank.name, bank.account
		if row.BankAccount == "" {
			out.WithoutAccount = append(out.WithoutAccount, row)
			continue
		}
		out.Transfers = append(out.Transfers, row)
		out.Total = money.Round(out.Total+row.Amount, decimals)
	}
	sort.Slice(out.Transfers, func(i, j int) bool { return out.Transfers[i].EmployeeName < out.Transfers[j].EmployeeName })
	return out, nil
}
