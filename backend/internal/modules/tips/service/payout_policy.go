package service

import (
	"context"
	"slices"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// saleBatch is how many sales are read at once.
const saleBatch = 500

// requireTipPolicy asks tips.guard_policy about paying these tips, with the
// sales they were left on: a payout is judged by the share of the sales it is
// as well as by its size.
func (s *Service) requireTipPolicy(ctx context.Context, employeeID string, rows []tipRow, amount float64) error {
	sales, err := s.tippedSales(ctx, rows)
	if err != nil {
		return err
	}
	policy := EvaluateTipGuardPolicy(ctx, "payout", amount, sales, amount)
	if policy.err != nil {
		return policy.err
	}
	because := ""
	if policy.reason != "" {
		because = " (" + strings.ReplaceAll(policy.reason, "_", " ") + ")"
	}
	if !policy.allowed {
		return logicinvoke.Refused(ctx, tipsGuardPolicyLogicKey, apperr.Validation("tip payout is blocked by company tips policy"+because))
	}
	if !policy.own || !policy.requiresApproval {
		return nil
	}
	return s.requireApprover(ctx, employeeID, because)
}

// requireApprover lets a payout that needs approval through for the person who
// may give it: a manager paying somebody else. Whoever runs the company with
// nobody beside them who could approve pays their own.
func (s *Service) requireApprover(ctx context.Context, employeeID, because string) error {
	limits, err := s.authz.CheckPermissionWithLimits(ctx, "tipentry", plugincaps.ActionEdit)
	if err != nil {
		return err
	}
	if !limits.CanApproveOrders {
		return logicinvoke.Refused(ctx, tipsGuardPolicyLogicKey,
			apperr.Forbidden("this tip payout needs a manager's approval"+because+": ask a manager to pay it out"))
	}
	own, err := s.isCaller(ctx, employeeID)
	if err != nil || !own {
		return err
	}
	sole, err := entityplugin.SoleReviewer(ctx, entityplugin.Reviewers{Authz: s.authz, Resource: "tipentry", Action: plugincaps.ActionEdit})
	if err != nil {
		return err
	}
	if !sole {
		return logicinvoke.Refused(ctx, tipsGuardPolicyLogicKey,
			apperr.Forbidden("this tip payout needs a manager's approval"+because+": your own tips are paid out by another manager"))
	}
	return nil
}

func (s *Service) isCaller(ctx context.Context, employeeID string) (bool, error) {
	employeeID = strings.TrimSpace(employeeID)
	if employeeID == "" {
		return false, nil
	}
	scope := tenant.FromContext(ctx)
	scopedEmp := strings.TrimSpace(scope.EmployeeID)
	scopedUser := strings.TrimSpace(scope.UserID)
	if (scopedEmp != "" && employeeID == scopedEmp) || (scopedUser != "" && employeeID == scopedUser) {
		return true, nil
	}
	employee, err := s.crud.Get(ctx, "Employee", employeeID)
	if err != nil && !apperr.IsNotFound(err) {
		return false, err
	}
	userID := strings.TrimSpace(conv.AsString(employee["user_id"]))
	return userID != "" && userID == scopedUser, nil
}

// tippedSales is what the sales the tips were left on came to, without the
// tips: checkout compares a tip with the same figure.
func (s *Service) tippedSales(ctx context.Context, rows []tipRow) (float64, error) {
	var ids []string
	for _, r := range rows {
		if r.SaleID != "" {
			ids = append(ids, r.SaleID)
		}
	}
	slices.Sort(ids)
	total := decimal.Zero
	for batch := range slices.Chunk(slices.Compact(ids), saleBatch) {
		scope := tenant.FromContext(ctx)
		sales, _, err := s.crud.List(ctx, "Sale", map[string]any{
			"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "id": map[string]any{"$in": batch},
			"__fields": []string{"id", "total"}, "__skip_total": true, "include_archived": true,
		}, saleBatch, 0)
		if err != nil {
			return 0, err
		}
		for _, sale := range sales {
			total = total.Add(decimal.NewFromFloat(conv.ToFloat64(sale["total"])))
		}
	}
	return total.InexactFloat64(), nil
}
