package service

import (
	"context"

	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RunActions are the payroll run lifecycle actions after calculation.
type RunActions interface {
	SettlementActions
	SubmitPayrollRun(context.Context, payrolltypes.PayrollRunRequest) (payrolltypes.PayrollRunResult, error)
	ApprovePayrollRun(context.Context, payrolltypes.PayrollRunRequest) (payrolltypes.PayrollRunResult, error)
	CancelPayrollRun(context.Context, payrolltypes.CancelPayrollRunRequest) (payrolltypes.CancelPayrollRunResult, error)
	PayPayrollRun(context.Context, payrolltypes.PayPayrollRunRequest) (payrolltypes.PayPayrollRunResult, error)
	PayslipPaymentFailed(context.Context, payrolltypes.PayslipPaymentFailedRequest) (payrolltypes.PayslipPaymentFailedResult, error)
	ChangeBookingDate(context.Context, payrolltypes.PayrollBookingDateRequest) (payrolltypes.PayrollBookingDateResult, error)
	RemitPayrollLiability(context.Context, payrolltypes.RemitPayrollLiabilityRequest) (payrolltypes.RemitPayrollLiabilityResult, error)
	ReversePayrollRun(context.Context, payrolltypes.ReversePayrollRunRequest) (payrolltypes.ReversePayrollRunResult, error)
	PayrollBankFile(context.Context, payrolltypes.PayrollBankFileRequest) (payrolltypes.PayrollBankFile, error)
	ApprovePayItems(context.Context, payrolltypes.PayItemsRequest) (payrolltypes.ApprovePayItemsResult, error)
	CancelPayItem(context.Context, payrolltypes.CancelPayItemRequest) (payrolltypes.CancelPayItemResult, error)
	ImportPayItems(context.Context, payrolltypes.ImportPayItemsRequest) (payrolltypes.ImportPayItemsResult, error)
	PaidHours(context.Context, payrolltypes.PaidHoursRequest) (payrolltypes.PaidHours, error)
	CorrectPaidHours(context.Context, payrolltypes.CorrectPaidHoursRequest) (payrolltypes.CorrectPaidHoursResult, error)
	LoanActions
}

// RegisterFunctions wires payroll into the platform function registry:
// calculating a run (svc) and the run lifecycle after it (runs).
func RegisterFunctions(registry *functions.Registry, svc *Service, runs RunActions) {
	// Calculating a payroll run (payrollrun:create) is one duty; approving it
	// (payrollrun:approve) and paying it (payrollrun:edit) are others.
	functions.RegisterTyped(registry, "processPayroll", svc.ProcessPayroll,
		functions.WithPermission("payrollrun", plugincaps.ActionCreate))
	// Everyone reads their own issued payslips; payroll staff the year's totals.
	functions.RegisterTyped(registry, "getMyPayslips", svc.GetMyPayslips, functions.WithAllowAll(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "getPayrollYearSummary", svc.GetPayrollYearSummary,
		functions.WithPermission("payrollrun", plugincaps.ActionView), functions.WithReadOnly(), functions.WithWholeCompany())
	// The register names what each person is paid and their tax and insurance
	// numbers: it needs employeecompensation:view as well.
	functions.RegisterTyped(registry, "getPayrollRegister", svc.GetPayrollRegister,
		functions.WithPermission("payrollrun", plugincaps.ActionView), functions.WithReadOnly(), functions.WithWholeCompany())
	// Asking for a calculated run's approval belongs to whoever calculates
	// runs; the workflow (approval chain or approval.route) names who decides.
	functions.RegisterTyped(registry, "submitPayrollRun", func(ctx context.Context, req payrolltypes.PayrollRunRequest) (any, error) {
		return runs.SubmitPayrollRun(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionCreate),
		functions.WithLifecycle(functions.Lifecycle{Entity: "payrollRun", IDKey: "payroll_run_id"}))
	functions.RegisterTyped(registry, "approvePayrollRun", func(ctx context.Context, req payrolltypes.PayrollRunRequest) (any, error) {
		return runs.ApprovePayrollRun(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "payrollRun", IDKey: "payroll_run_id"}))
	// Discarding an unapproved run belongs to whoever calculates runs.
	functions.RegisterTyped(registry, "cancelPayrollRun", func(ctx context.Context, req payrolltypes.CancelPayrollRunRequest) (any, error) {
		return runs.CancelPayrollRun(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionCreate),
		functions.WithLifecycle(functions.Lifecycle{Entity: "payrollRun", IDKey: "payroll_run_id"}))
	functions.RegisterTyped(registry, "payPayrollRun", func(ctx context.Context, req payrolltypes.PayPayrollRunRequest) (any, error) {
		return runs.PayPayrollRun(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "payrollRun", IDKey: "payroll_run_id"}))
	// A payment that came back is recorded by whoever pays the run.
	functions.RegisterTyped(registry, "markPayslipPaymentFailed", func(ctx context.Context, req payrolltypes.PayslipPaymentFailedRequest) (any, error) {
		return runs.PayslipPaymentFailed(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "payslip", Verb: "return_payment", IDKey: "payslip_id", ReasonKey: "reason", ReasonRequired: true}))
	// Which period bears the cost is decided with the approval.
	functions.RegisterTyped(registry, "changePayrollBookingDate", func(ctx context.Context, req payrolltypes.PayrollBookingDateRequest) (any, error) {
		return runs.ChangeBookingDate(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionApprove))
	// Undoing an approval is the approver's duty.
	functions.RegisterTyped(registry, "reversePayrollRun", func(ctx context.Context, req payrolltypes.ReversePayrollRunRequest) (any, error) {
		return runs.ReversePayrollRun(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "payrollRun", IDKey: "payroll_run_id", ReasonKey: "reason"}))
	// The bank file is part of paying a run.
	functions.RegisterTyped(registry, "getPayrollBankFile", func(ctx context.Context, req payrolltypes.PayrollBankFileRequest) (any, error) {
		return runs.PayrollBankFile(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionEdit), functions.WithReadOnly(), functions.WithWholeCompany())
	// Paying withholdings over is a payment duty like paying a run.
	functions.RegisterTyped(registry, "remitPayrollLiability", func(ctx context.Context, req payrolltypes.RemitPayrollLiabilityRequest) (any, error) {
		return runs.RemitPayrollLiability(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionEdit))
	registerPayItemFunctions(registry, runs)
	registerLoanFunctions(registry, svc, runs)
	registerSettlementFunctions(registry, runs)
}

// SettlementActions are the steps of a final settlement.
type SettlementActions interface {
	PrepareSettlement(context.Context, payrolltypes.PrepareSettlementRequest) (*payrolltypes.Settlement, error)
	GetSettlement(context.Context, payrolltypes.SettlementRequest) (payrolltypes.SettlementAnswer, error)
	ApproveSettlement(context.Context, payrolltypes.SettlementRequest) (payrolltypes.SettlementResult, error)
	CancelSettlement(context.Context, payrolltypes.SettlementRequest) (payrolltypes.SettlementResult, error)
}

// registerSettlementFunctions wires final settlements: preparing one (create)
// and approving it (approve) are separate duties, as for a run.
func registerSettlementFunctions(registry *functions.Registry, runs SettlementActions) {
	functions.RegisterTyped(registry, "getFinalSettlement", func(ctx context.Context, req payrolltypes.SettlementRequest) (any, error) {
		return runs.GetSettlement(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "prepareFinalSettlement", func(ctx context.Context, req payrolltypes.PrepareSettlementRequest) (any, error) {
		return runs.PrepareSettlement(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionCreate), functions.WithRecord("Employee", "employee_id"))
	functions.RegisterTyped(registry, "approveFinalSettlement", func(ctx context.Context, req payrolltypes.SettlementRequest) (any, error) {
		return runs.ApproveSettlement(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "finalSettlement", Verb: "approve"}))
	functions.RegisterTyped(registry, "cancelFinalSettlement", func(ctx context.Context, req payrolltypes.SettlementRequest) (any, error) {
		return runs.CancelSettlement(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionCreate),
		functions.WithLifecycle(functions.Lifecycle{Entity: "finalSettlement", Verb: "cancel", ReasonKey: "reason", ReasonRequired: true}))
}

// registerPayItemFunctions wires pay items: writing them (create) and
// approving them (approve) are separate duties, as for a run.
func registerPayItemFunctions(registry *functions.Registry, runs RunActions) {
	functions.RegisterTyped(registry, "approvePayrollPayItems", func(ctx context.Context, req payrolltypes.PayItemsRequest) (any, error) {
		return runs.ApprovePayItems(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "payrollPayItem", Verb: "approve"}))
	functions.RegisterTyped(registry, "cancelPayrollPayItem", func(ctx context.Context, req payrolltypes.CancelPayItemRequest) (any, error) {
		return runs.CancelPayItem(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionCreate),
		functions.WithLifecycle(functions.Lifecycle{Entity: "payrollPayItem", Verb: "cancel", ReasonKey: "reason", ReasonRequired: true}))
	functions.RegisterTyped(registry, "importPayrollPayItems", func(ctx context.Context, req payrolltypes.ImportPayItemsRequest) (any, error) {
		return runs.ImportPayItems(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionCreate))
	// Hours wrong on a timesheet payroll already paid are settled by a draft
	// pay item, approved like any other.
	functions.RegisterTyped(registry, "getPaidHours", func(ctx context.Context, req payrolltypes.PaidHoursRequest) (any, error) {
		return runs.PaidHours(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionCreate), functions.WithReadOnly())
	functions.RegisterTyped(registry, "correctPaidHours", func(ctx context.Context, req payrolltypes.CorrectPaidHoursRequest) (any, error) {
		return runs.CorrectPaidHours(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionCreate), functions.WithRecord("Timesheet", "timesheet_id"))
}
