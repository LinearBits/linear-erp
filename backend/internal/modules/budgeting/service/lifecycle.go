package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// Budget lifecycle: a budget (finance Budget entity, the header grouping its
// lines) is draft -> (pending, while its approval chain decides) -> approved
// -> closed; approveBudget is in budget_approval.go. Its approved or locked
// lines are enforced while it is approved; closing it ends enforcement. A
// budget line is draft -> approved -> locked through approveBudgetLine and
// lockBudgetLine. A generic write may only keep a draft.

func (s *Service) applyTransition(ctx context.Context, spanName, label string, data map[string]any, transition entityplugin.LifecycleTransition) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service."+spanName)
	defer span.End()
	transition.EntityLabel = label
	transition.RequiredMessage = label + " is required"
	return entityplugin.ApplyLifecycleAction(ctx, data, entityplugin.LifecycleAction{Transition: transition})
}

// CloseBudget ends an approved budget: its lines are no longer enforced.
func (s *Service) CloseBudget(ctx context.Context, data map[string]any) error {
	return s.applyTransition(ctx, "CloseBudget", "budget", data, entityplugin.LifecycleTransition{
		From:        []string{"approved"},
		To:          "closed",
		FromMessage: "only an approved budget can be closed",
	})
}

// ApproveBudgetLine transitions a draft budget line to approved.
func (s *Service) ApproveBudgetLine(ctx context.Context, data map[string]any) error {
	return s.applyTransition(ctx, "ApproveBudgetLine", "budget line", data, entityplugin.LifecycleTransition{
		From:        []string{"draft"},
		To:          "approved",
		FromMessage: "only draft budget lines can be approved",
	})
}

// LockBudgetLine transitions an approved budget line to locked.
func (s *Service) LockBudgetLine(ctx context.Context, data map[string]any) error {
	return s.applyTransition(ctx, "LockBudgetLine", "budget line", data, entityplugin.LifecycleTransition{
		From:        []string{"approved"},
		To:          "locked",
		FromMessage: "only approved budget lines can be locked",
	})
}
