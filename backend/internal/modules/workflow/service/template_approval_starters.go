package service

import (
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
)

// Built-in approval chain starters: the chains a shop usually wants on day
// one, with the roles every company has (manager, supervisor, company admin;
// a company administrator may decide any of them, approvalchain.RoleSatisfies).
// Installing one creates an approval chain for the record type with these
// stages; the chain editor changes amounts, stages and approvers afterwards.
const (
	builtinApprovalStarterPrefix  = "builtin-approval:"
	workflowTemplateSourceBuiltin = "builtin"
	starterRoleManager            = "manager"
)

var builtinApprovalStarters = []wftypes.WorkflowStarterTemplate{
	{
		ID: builtinApprovalStarterPrefix + "purchase-order", TemplateKey: "approval-purchase-order",
		Name:        "Purchase order approval",
		Description: "Submitted purchase orders are approved by a manager, then by a company admin, before they are sent to the supplier.",
		Trigger:     "purchase_order.submitted", Category: "approval", Kind: "approval",
		RecordType: approvalchain.RecordPurchaseOrder,
		ApprovalStages: []wftypes.ApprovalStarterStage{
			{Name: "Manager approval", Role: starterRoleManager},
			{Name: "Company admin approval", Role: approvalchain.RoleCompanyAdmin},
		},
		Tags: []string{"approval", approvalchain.RecordPurchaseOrder, "purchasing"}, Source: workflowTemplateSourceBuiltin,
	},
	{
		ID: builtinApprovalStarterPrefix + "expense", TemplateKey: "approval-expense",
		Name:        "Expense approval",
		Description: "Submitted expenses are approved by a manager, then by a company admin, before they are booked and reimbursed.",
		Trigger:     "expense.submitted", Category: "approval", Kind: "approval",
		RecordType: approvalchain.RecordExpense,
		ApprovalStages: []wftypes.ApprovalStarterStage{
			{Name: "Manager approval", Role: starterRoleManager},
			{Name: "Company admin approval", Role: approvalchain.RoleCompanyAdmin},
		},
		Tags: []string{"approval", approvalchain.RecordExpense, "finance"}, Source: workflowTemplateSourceBuiltin,
	},
	{
		ID: builtinApprovalStarterPrefix + "leave-request", TemplateKey: "approval-leave-request",
		Name:        "Leave request approval",
		Description: "Leave requests are approved by the supervisor, then by a manager.",
		Trigger:     "leave.requested", Category: "approval", Kind: "approval",
		RecordType: approvalchain.RecordLeaveRequest,
		ApprovalStages: []wftypes.ApprovalStarterStage{
			{Name: "Supervisor approval", Role: approvalchain.RoleSupervisor},
			{Name: "Manager approval", Role: starterRoleManager},
		},
		Tags: []string{"approval", approvalchain.RecordLeaveRequest, "hr"}, Source: workflowTemplateSourceBuiltin,
	},
}

// BuiltinApprovalStarters returns the built-in approval chain starters.
func BuiltinApprovalStarters() []wftypes.WorkflowStarterTemplate {
	out := make([]wftypes.WorkflowStarterTemplate, len(builtinApprovalStarters))
	for i, starter := range builtinApprovalStarters {
		starter.ApprovalStages = append([]wftypes.ApprovalStarterStage(nil), starter.ApprovalStages...)
		starter.Tags = append([]string(nil), starter.Tags...)
		out[i] = starter
	}
	return out
}
