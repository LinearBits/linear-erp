package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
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
	registerMove(registry, svc, "closeBudget", "Budget", "budget", svc.CloseBudget)
	registerMove(registry, svc, "approveBudgetLine", "BudgetLine", "budgetline", svc.ApproveBudgetLine)
	registerMove(registry, svc, "lockBudgetLine", "BudgetLine", "budgetline", svc.LockBudgetLine)
}

// registerMove registers an action that moves a stored budget or line on. It
// runs in one transaction with the row locked, so a rule of the company can
// refuse the move and nothing of it stays.
func registerMove(registry *functions.Registry, svc *Service, name, entity, resource string, move crud.ActionFunc) {
	functions.RegisterTyped(registry, name, func(ctx context.Context, req functions.LifecycleRequest) (map[string]any, error) {
		return crud.ApplyEntityActionLocked(ctx, svc.deps, crud.ApplyActionConfig{
			EntityName: entity, CRUD: svc.deps.CRUD, Actions: map[string]crud.ActionFunc{"move": move},
		}, req.ID, "move")
	}, functions.WithPermission(resource, plugincaps.ActionApprove), functions.WithLifecycle(functions.Lifecycle{Entity: entity}))
}
