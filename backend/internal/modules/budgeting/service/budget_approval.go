package service

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Budget approval: approveBudget puts a draft budget in force, unless an
// active budget approval chain covers its total. Then the budget waits,
// pending, for the chain's approvers in the Approvals inbox (its lines cannot
// change meanwhile); the chain's last decision approves it or returns it to
// draft. Approving publishes budget.approved.

const (
	budgetStatusPending        = "pending"
	budgetWaitsForChainMessage = "This budget is waiting for approval. Its approvers decide it in the Approvals inbox."
)

// RegisterApprovalOutcome sets how a closed budget chain request moves its
// budget.
func (s *Service) RegisterApprovalOutcome() {
	approvalchain.RegisterOutcome(approvalchain.RecordBudget, s.applyBudgetChainOutcome)
}

// ApproveBudget approves a draft budget or sends it to its approval chain.
func (s *Service) ApproveBudget(ctx context.Context, req functions.LifecycleRequest) (map[string]any, error) {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return nil, apperr.Validation("id is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out map[string]any
	err = s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		budget, err := s.lockBudget(txCtx, resolved, id)
		if err != nil {
			return err
		}
		switch st := budgetStatus(budget); st {
		case "approved":
			out = budget
			return nil
		case budgetStatusPending:
			// A pending budget whose request was withdrawn is routed again.
			pending, err := route.LockedPendingApprovalWorkflow(txCtx, s.deps.CRUD, approvalchain.RecordBudget, id)
			if err != nil {
				return err
			}
			if pending != nil {
				return apperr.Conflict(budgetWaitsForChainMessage)
			}
		case "draft":
		default:
			return apperr.Validation("only a draft budget can be approved")
		}
		total, _ := conv.AsFloat64(budget["total_amount"])
		requesters := []string{tenant.FromContext(txCtx).UserID, conv.AsString(budget["created_by_id"])}
		request, err := approvalchain.Route(txCtx, s.deps.CRUD, approvalchain.RecordBudget, id,
			"Budget "+conv.AsString(budget["name"]), total, requesters, time.Now())
		if err != nil {
			return err
		}
		if request != nil {
			out, err = s.moveBudget(txCtx, budget, budgetStatusPending)
			return err
		}
		out, err = s.approveLockedBudget(txCtx, resolved, budget)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// applyBudgetChainOutcome approves (approved) or returns to draft (rejected)
// the budget whose chain request just closed, in the transaction that records
// the decision. The chain's approvers are the authority.
func (s *Service) applyBudgetChainOutcome(ctx context.Context, budgetID, decision, _ string) error {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	return s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		budget, err := s.lockBudget(txCtx, resolved, budgetID)
		if err != nil {
			return err
		}
		if st := budgetStatus(budget); st != budgetStatusPending {
			return apperr.Conflict("the budget is " + st + ", not waiting for approval")
		}
		switch decision {
		case approvalchain.StatusApproved:
			_, err = s.approveLockedBudget(txCtx, resolved, budget)
		case approvalchain.StatusRejected:
			_, err = s.moveBudget(txCtx, budget, "draft")
		default:
			err = apperr.Validation("unknown approval decision " + decision)
		}
		return err
	})
}

// moveBudget sets the status of a locked budget and announces the move.
func (s *Service) moveBudget(txCtx context.Context, budget map[string]any, status string) (map[string]any, error) {
	id := conv.AsString(budget["id"])
	updated, err := s.deps.CRUD.Update(txCtx, "Budget", id, map[string]any{"status": status})
	if err != nil {
		return nil, err
	}
	return updated, crud.PublishStatusChange(txCtx, "Budget", id, budget, updated)
}

func (s *Service) approveLockedBudget(txCtx context.Context, resolved tenant.ResolvedScope, budget map[string]any) (map[string]any, error) {
	id := conv.AsString(budget["id"])
	updated, err := s.deps.CRUD.Update(txCtx, "Budget", id, map[string]any{"status": "approved"})
	if err != nil {
		return nil, err
	}
	total, _ := conv.AsFloat64(budget["total_amount"])
	payload := maps.Clone(updated)
	maps.Copy(payload, map[string]any{
		"id":           id,
		"name":         conv.AsString(budget["name"]),
		"fiscal_year":  conv.AsString(budget["fiscal_year"]),
		"total_amount": total,
		"approved_by":  tenant.FromContext(txCtx).UserID,
	})
	if err := events.PublishDomainEvent(rulehooks.WithBefore(txCtx, budget), s.deps.EventBus, s.deps.Outbox, events.BudgetApproved,
		resolved.TenantID, resolved.CompanyID, id, "Budget",
		events.MarkRecordChange(payload, events.RecordUpdated, budgetStatus(budget), "approved")); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) lockBudget(txCtx context.Context, resolved tenant.ResolvedScope, id string) (map[string]any, error) {
	rows, _, err := s.deps.CRUD.ListForUpdate(txCtx, "Budget", map[string]any{
		"id": id, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("lock budget: %w", err)
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound("Budget", id)
	}
	return rows[0], nil
}

func budgetStatus(budget map[string]any) string {
	return strings.ToLower(strings.TrimSpace(conv.AsString(budget["status"])))
}
