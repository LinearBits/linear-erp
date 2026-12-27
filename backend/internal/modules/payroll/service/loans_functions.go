package service

import (
	"context"

	payrolltypes "github.com/LinearBits/linear-erp/internal/modules/payroll/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// LoanActions are the steps of a salary advance or staff loan.
type LoanActions interface {
	ApproveLoan(context.Context, payrolltypes.LoanRequest) (payrolltypes.LoanResult, error)
	RejectLoan(context.Context, payrolltypes.LoanRequest) (payrolltypes.LoanResult, error)
	CancelLoan(context.Context, payrolltypes.LoanRequest) (payrolltypes.LoanResult, error)
	RescheduleLoan(context.Context, payrolltypes.RescheduleLoanRequest) (payrolltypes.LoanResult, error)
	PayOutLoan(context.Context, payrolltypes.PayOutLoanRequest) (payrolltypes.LoanResult, error)
	RepayLoan(context.Context, payrolltypes.LoanRepaymentRequest) (payrolltypes.LoanResult, error)
	WriteOffLoan(context.Context, payrolltypes.LoanRequest) (payrolltypes.LoanResult, error)
	ReverseLoanEntry(context.Context, payrolltypes.ReverseLoanEntryRequest) (payrolltypes.LoanResult, error)
	WithdrawMyLoanRequest(context.Context, payrolltypes.LoanRequest) (payrolltypes.LoanResult, error)
}

// registerLoanFunctions wires staff loans with the duties of a payroll run:
// approve decides on what is lent, taken and forgiven; edit moves money.
func registerLoanFunctions(registry *functions.Registry, svc *Service, runs LoanActions) {
	aboutLoan := functions.WithRecord(payrolltypes.EntityEmployeeLoan, "id")
	step := func(name string, fn func(LoanActions, context.Context, payrolltypes.LoanRequest) (payrolltypes.LoanResult, error), action string, lifecycle functions.Lifecycle) {
		lifecycle.Entity = "employeeLoan"
		functions.RegisterTyped(registry, name, func(ctx context.Context, req payrolltypes.LoanRequest) (any, error) {
			return fn(runs, ctx, req)
		}, functions.WithPermission("payrollrun", action), functions.WithLifecycle(lifecycle))
	}
	step("approveEmployeeLoan", LoanActions.ApproveLoan, plugincaps.ActionApprove, functions.Lifecycle{Verb: "approve"})
	step("rejectEmployeeLoan", LoanActions.RejectLoan, plugincaps.ActionApprove, functions.Lifecycle{Verb: "reject", ReasonKey: "reason", ReasonRequired: true})
	step("cancelEmployeeLoan", LoanActions.CancelLoan, plugincaps.ActionApprove, functions.Lifecycle{Verb: "cancel", ReasonKey: "reason", ReasonRequired: true})
	step("writeOffEmployeeLoan", LoanActions.WriteOffLoan, plugincaps.ActionApprove, functions.Lifecycle{Verb: "write_off", ReasonKey: "reason", ReasonRequired: true})
	functions.RegisterTyped(registry, "rescheduleEmployeeLoan", func(ctx context.Context, req payrolltypes.RescheduleLoanRequest) (any, error) {
		return runs.RescheduleLoan(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionApprove), aboutLoan)
	functions.RegisterTyped(registry, "reverseEmployeeLoanEntry", func(ctx context.Context, req payrolltypes.ReverseLoanEntryRequest) (any, error) {
		return runs.ReverseLoanEntry(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "employeeLoanEntry", Verb: "reverse", IDKey: "entry_id", ReasonKey: "reason", ReasonRequired: true}))
	functions.RegisterTyped(registry, "payOutEmployeeLoan", func(ctx context.Context, req payrolltypes.PayOutLoanRequest) (any, error) {
		return runs.PayOutLoan(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: "employeeLoan", Verb: "pay_out"}))
	functions.RegisterTyped(registry, "recordEmployeeLoanRepayment", func(ctx context.Context, req payrolltypes.LoanRepaymentRequest) (any, error) {
		return runs.RepayLoan(ctx, req)
	}, functions.WithPermission("payrollrun", plugincaps.ActionEdit), aboutLoan)
	// Everyone reads their own loans, and asks for one where the company's HR
	// settings let them.
	functions.RegisterTyped(registry, "getMyLoans", svc.GetMyLoans, functions.WithAllowAll(), functions.WithReadOnly())
	functions.RegisterTyped(registry, "requestMyLoan", svc.RequestLoan, functions.WithAllowAll())
	functions.RegisterTyped(registry, "withdrawMyLoanRequest", func(ctx context.Context, req payrolltypes.LoanRequest) (any, error) {
		return runs.WithdrawMyLoanRequest(ctx, req)
	}, functions.WithAllowAll(), aboutLoan)
}
