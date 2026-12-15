package service

import (
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// RegisterFunctions wires the budget and budget line lifecycle actions into
// the platform function registry. Each is an approval: budget:approve for a
// budget, budgetline:approve for a line.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	// approveBudget approves a draft or sends it to its approval chain.
	functions.RegisterTyped(registry, "approveBudget", svc.ApproveBudget,
		functions.WithPermission("budget", plugincaps.ActionApprove),
		functions.WithLifecycle(functions.Lifecycle{Entity: "budget"}))
	functions.RegisterMapLifecycleWithDeps(registry, "closeBudget", "budget",
		"budget", plugincaps.ActionApprove, svc.Deps(), svc.CloseBudget)
	functions.RegisterMapLifecycleWithDeps(registry, "approveBudgetLine", "budgetLine",
		"budgetline", plugincaps.ActionApprove, svc.Deps(), svc.ApproveBudgetLine)
	functions.RegisterMapLifecycleWithDeps(registry, "lockBudgetLine", "budgetLine",
		"budgetline", plugincaps.ActionApprove, svc.Deps(), svc.LockBudgetLine)
}
