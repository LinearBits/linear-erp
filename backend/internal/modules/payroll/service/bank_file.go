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
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// PayrollBankFile lists what the bank pays each employee of an approved run:
// net pay to the employee's bank account, of the payslips not paid yet (of a
// paid run, or for one payment: those paid already). Employees without a bank
// account are listed apart, to be paid another way.
func (p *payrollRunPort) PayrollBankFile(ctx context.Context, req payrolltypes.PayrollBankFileRequest) (payrolltypes.PayrollBankFile, error) {
	authz := p.authz
	if authz == nil {
		authz = pluginkit.AuthorizationFromRegistry(p.registry)
	}
	if err := authz.CheckPermission(ctx, "employeecompensation", plugincaps.ActionView); err != nil {
		return payrolltypes.PayrollBankFile{}, err
	}
	if plugincaps.SeesPartOfCompany(ctx, authz, "payrollrun") {
		return payrolltypes.PayrollBankFile{}, apperr.Forbidden("The payroll bank file covers the whole company, and your role covers only part of it.")
	}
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
	if status != runApproved && status != runPartlyPaid && status != runPaid {
		return payrolltypes.PayrollBankFile{}, apperr.Validation(fmt.Sprintf("payroll run status %q has no bank file; approve the run first", status))
	}
	all, err := approvedSlips(ctx, crud, run, req.CompanyID)
	if err != nil {
		return payrolltypes.PayrollBankFile{}, err
	}
	payments, err := runPayments(ctx, crud, req.CompanyID, req.PayrollRunID)
	if err != nil {
		return payrolltypes.PayrollBankFile{}, err
	}
	slips, err := bankFileSlips(status, strings.TrimSpace(req.PaymentID), all, payments)
	if err != nil {
		return payrolltypes.PayrollBankFile{}, err
	}
	out := payrolltypes.PayrollBankFile{
		RunNumber: conv.FirstString(run, "run_number"), PayDate: dateOnly(run["pay_date"]),
		Currency:  conv.FirstString(run, "currency"),
		Transfers: []payrolltypes.PayrollBankTransfer{}, WithoutAccount: []payrolltypes.PayrollBankTransfer{},
	}
	decimals := runDecimals(run)
	payees := make([]payrolltypes.PayrollBankTransfer, 0, len(slips))
	employeeIDs := make([]any, 0, len(slips))
	seen := make(map[string]bool, len(slips))
	for _, slip := range slips {
		amount := money.Round(conv.ToFloat64(slip["net_pay"]), decimals)
		if amount == 0 {
			continue
		}
		employeeID := conv.FirstString(slip, "employee_id")
		if employeeID == "" {
			return payrolltypes.PayrollBankFile{}, apperr.Validation("payslip " + conv.FirstString(slip, "id") + " has no employee")
		}
		if !seen[employeeID] {
			seen[employeeID] = true
			employeeIDs = append(employeeIDs, employeeID)
		}
		payees = append(payees, payrolltypes.PayrollBankTransfer{
			PayslipID: conv.FirstString(slip, "id"), EmployeeID: employeeID, EmployeeName: conv.FirstString(slip, "employee_name"), Amount: amount,
			Reference: strings.TrimSpace(out.RunNumber + " " + conv.FirstString(slip, "period_end")),
		})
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
			// A list of employees leaves the bank details out unless named.
			"__fields": []string{"id", "bank_name", "bank_account_number"},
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

// bankFileSlips are the payslips a bank file is for: one payment's, else the
// run's unpaid ones, else (a paid run) those paid through the bank. Whoever
// was paid in cash must not be paid again by the bank.
func bankFileSlips(status, paymentID string, all runSlips, payments []map[string]any) ([]map[string]any, error) {
	if paymentID == "" && status != runPaid {
		return all.unpaid, nil
	}
	if paymentID != "" {
		if payment := findRow(payments, paymentID); payment == nil || conv.FirstString(payment, "kind") != payrolltypes.PaymentKindPayment {
			return nil, apperr.NotFound(payrolltypes.EntityPayrollPayment, paymentID)
		}
	}
	var out []map[string]any
	for _, slip := range all.paid {
		by := conv.FirstString(slip, "payroll_payment_id")
		payment := findRow(payments, by)
		if (paymentID != "" && by == paymentID) || (paymentID == "" && (payment == nil || conv.FirstString(payment, "method") == payrolltypes.PaymentMethodBank)) {
			out = append(out, slip)
		}
	}
	return out, nil
}
