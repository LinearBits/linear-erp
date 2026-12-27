package service

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const inventoryAdjustmentPolicyLogicKey = "inventory.adjustment_policy"

// The adjustment_type of stock that changes without a stock adjustment of its
// own.
const (
	stockCountChange   = "stock_count"
	transferLossChange = "transfer_loss"
)

// stockChange is a change of stock as inventory.adjustment_policy is asked
// about it.
type stockChange struct {
	// quantity is negative when stock goes down.
	quantity       float64
	valueAtCost    float64
	adjustmentType string
	reason         string
	requesterRole  string
	// roleLimit is what the role may change without approval, 0 without a limit.
	roleLimit int
}

func (c stockChange) input() map[string]any {
	return map[string]any{
		"quantity_delta":  math.Abs(c.quantity),
		"quantity_change": c.quantity,
		"adjustment_type": c.adjustmentType,
		"value_at_cost":   c.valueAtCost,
		"reason":          strings.TrimSpace(c.reason),
		"requester_role":  strings.TrimSpace(c.requesterRole),
		"role_limit":      float64(c.roleLimit),
	}
}

type stockAdjustmentPolicyResult struct {
	usedLogic bool
	// own is set for a rule the company wrote itself. It is also followed where
	// the platform's rule never had a say.
	own              bool
	requiresApproval bool
	// maxQty is the most that goes through without approval, 0 without a limit.
	maxQty float64
	reason string
}

// needsApproval reports whether a change of that size waits for approval.
func (r stockAdjustmentPolicyResult) needsApproval(quantity float64) bool {
	return r.requiresApproval || (r.maxQty > 0 && math.Abs(quantity) > r.maxQty)
}

// evaluateStockAdjustmentPolicy puts a change of stock to
// inventory.adjustment_policy. A change the rule refuses is a validation
// error; the caller sends one that needs approval (needsApproval) to its
// approvers.
func evaluateStockAdjustmentPolicy(ctx context.Context, change stockChange) (stockAdjustmentPolicyResult, error) {
	out := stockAdjustmentPolicyResult{maxQty: float64(change.roleLimit)}
	r, ok := logicinvoke.ResolveOptional(ctx, inventoryAdjustmentPolicyLogicKey, change.input())
	if !ok || r.Error != "" || !r.UsedLogic {
		return out, nil
	}
	out.usedLogic, out.own = true, r.Source.Own()
	reason, _ := logicinvoke.StringOutput(r.Output, "reason")
	out.reason = strings.TrimSpace(strings.ReplaceAll(reason, "_", " "))
	if allowed, found := logicinvoke.BoolOutput(r.Output, "allowed"); found && !allowed {
		if out.reason == "" {
			return out, logicinvoke.Refused(ctx, inventoryAdjustmentPolicyLogicKey, apperr.Validation("stock adjustment is not allowed by company policy"))
		}
		return out, logicinvoke.Refused(ctx, inventoryAdjustmentPolicyLogicKey,
			apperr.Validation(fmt.Sprintf("stock adjustment is not allowed by company policy (%s)", out.reason)))
	}
	if reqApproval, found := logicinvoke.BoolOutput(r.Output, "requires_approval"); found {
		out.requiresApproval = reqApproval
	}
	if maxQty, found := maxQtyOutput(r.Output); found {
		switch {
		case maxQty > 0:
			out.maxQty = maxQty
		case out.own && !repeatsRoleLimit(ctx, change):
			out.requiresApproval = true
		}
	}
	return out, nil
}

// maxQtyOutput is the rule's max_qty, false for a cell that was left empty.
func maxQtyOutput(output map[string]any) (float64, bool) {
	if text, isText := output["max_qty"].(string); isText && strings.TrimSpace(text) == "" {
		return 0, false
	}
	return logicinvoke.FloatOutput(output, "max_qty")
}

// repeatsRoleLimit reports whether the rule's max_qty of 0 is the role's own
// limit handed back, as every copy of the platform's rule does for a role
// without a limit, and not a rule that lets nobody change stock. Asked about the
// same change with a limit, such a rule answers that limit.
func repeatsRoleLimit(ctx context.Context, change stockChange) bool {
	if change.roleLimit > 0 {
		return false
	}
	change.roleLimit = int(math.Ceil(math.Abs(change.quantity))) + 1
	// The question is not a decision about the record.
	ctx, _ = logicinvoke.WithDecisions(ctx)
	r, ok := logicinvoke.ResolveOptional(ctx, inventoryAdjustmentPolicyLogicKey, change.input())
	if !ok || r.Error != "" {
		return false
	}
	maxQty, found := maxQtyOutput(r.Output)
	return found && maxQty == float64(change.roleLimit)
}

// policyApproval is whether a change of stock waits for an approval that a rule
// of the company's own asks for, and why.
type policyApproval struct {
	needed bool
	reason string
	// It is not the adjustment rule that asks for it but what says who approves
	// stock counts: the approval rule, or an approval chain.
	byApprovers, byChain bool
}

// note is why, for the person who asked for the change.
func (a policyApproval) note() string {
	switch {
	case !a.needed || a.reason != "" || a.byChain:
		return a.reason
	case a.byApprovers:
		return "Your company's approval rule says who approves it."
	}
	return "Your company's stock adjustment rule asks for it."
}

// about adds the rule's reason to the name its approvers know the record by.
func (a policyApproval) about(reference string) string {
	if !a.needed || a.reason == "" {
		return reference
	}
	return reference + ": " + a.reason
}

const adjustmentPolicyField = "adjustment_policy"

// withPolicyApproval is a stock adjustment's payload with why the company's rule
// wants it approved.
func withPolicyApproval(raw any, asked policyApproval) map[string]any {
	payload, _ := conv.JSONObject(raw)
	out := map[string]any{}
	maps.Copy(out, payload)
	out[adjustmentPolicyField] = map[string]any{"requires_approval": true, "reason": asked.note()}
	return out
}

// policyApprovalNote is what withPolicyApproval stored, while the adjustment
// waits for the approval.
func policyApprovalNote(adjustment map[string]any) string {
	if conv.AsString(adjustment["status"]) != stockAdjustmentPendingApproval {
		return ""
	}
	payload, _ := conv.JSONObject(adjustment["raw_payload"])
	policy, _ := conv.JSONObject(payload[adjustmentPolicyField])
	return conv.AsString(policy["reason"])
}

// checkStockCountAdjustmentPolicy puts every difference of a stock count to
// inventory.adjustment_policy, and says whether the company's own rule wants the
// count approved by more than whoever approves it directly. roleLimits are the
// direct approver's; nil while the count is handed in, and once an approval
// request decided it. Without a rule of the company's own the approver is held
// to their role's limit.
func (s *DefaultService) checkStockCountAdjustmentPolicy(
	ctx context.Context,
	lines []types.StockUpdateItem,
	role string,
	roleLimits *plugincaps.RoleLimits,
) (policyApproval, error) {
	var asked policyApproval
	roleLimit := 0
	if roleLimits != nil {
		roleLimit = roleLimits.MaxStockAdjustment
	}
	for _, line := range lines {
		qty := math.Abs(line.QuantityChange)
		if qty == 0 {
			continue
		}
		unitCost := line.UnitCost
		if unitCost == 0 && s.deps.CRUD != nil {
			cost, err := s.averageUnitCost(ctx, line.ProductID, line.VariantID)
			if err != nil {
				return asked, err
			}
			unitCost = cost
		}
		outcome, err := evaluateStockAdjustmentPolicy(ctx, stockChange{
			quantity: line.QuantityChange, valueAtCost: unitCost * qty, adjustmentType: stockCountChange, reason: "stock_count",
			requesterRole: role, roleLimit: roleLimit,
		})
		if err != nil {
			return asked, err
		}
		if outcome.own {
			if !asked.needed && outcome.needsApproval(qty) {
				asked = policyApproval{needed: true, reason: outcome.reason}
			}
			continue
		}
		if roleLimits == nil {
			continue
		}
		if err := checkStockAdjustmentLimit(plugincaps.RoleLimits{MaxStockAdjustment: int(outcome.maxQty)}, []types.StockUpdateItem{line}); err != nil {
			return asked, err
		}
	}
	return asked, nil
}

// checkTransferLossPolicy puts what a transfer arrived short of to the
// company's own rule: it leaves the books as lost. The goods that did arrive
// cannot wait for an approval request, so a loss the rule wants approved is
// received by somebody who approves stock adjustments.
func (s *DefaultService) checkTransferLossPolicy(ctx context.Context, resolved tenant.ResolvedScope, transferID string, lost []types.StockUpdateItem) error {
	roleLimit := 0
	if s.auth != nil {
		limits, err := s.auth.CheckPermissionWithLimits(plugincaps.WithSilentPermissionCheck(ctx), "stocklevel", plugincaps.ActionEdit)
		if err == nil {
			limits, err = s.withCompanyAdjustmentLimit(ctx, resolved, limits)
			if err != nil {
				return err
			}
			roleLimit = limits.MaxStockAdjustment
		}
	}
	for _, line := range lost {
		value := line.UnitCost * math.Abs(line.QuantityChange)
		outcome, err := evaluateStockAdjustmentPolicy(ctx, stockChange{
			quantity: line.QuantityChange, valueAtCost: value, adjustmentType: transferLossChange, reason: transferLossChange,
			requesterRole: tenant.FromContext(ctx).Role, roleLimit: roleLimit,
		})
		if !outcome.own {
			continue
		}
		if err != nil {
			return err
		}
		if !outcome.needsApproval(line.QuantityChange) {
			continue
		}
		approves, approvers := approvesStockChange(ctx, approvalchain.RecordStockAdjustment, transferID, value)
		if approves {
			continue
		}
		why := ""
		if outcome.reason != "" {
			why = " (" + outcome.reason + ")"
		}
		return logicinvoke.Refused(ctx, inventoryAdjustmentPolicyLogicKey, apperr.Forbidden(fmt.Sprintf(
			"Your company's stock adjustment rule asks for approval before what did not arrive is written off%s. Ask a %s to receive this transfer.",
			why, strings.ReplaceAll(strings.Join(approvers, " or "), "_", " "))))
	}
	return nil
}

// approvesStockChange reports whether the caller is one of those who approve a
// change of stock of that value, and who they are: the roles the approval rules
// name, and always the company administrator.
func approvesStockChange(ctx context.Context, recordType, recordID string, value float64) (bool, []string) {
	scope := tenant.FromContext(ctx)
	routed := route.PreviewApprovalRoute(ctx, recordType, recordID, value, scope.Role)
	approvers := approvalchain.WithAdminApprover(routed.ApproverChain)
	return routed.AutoApprove || slices.ContainsFunc(approvers, func(role string) bool {
		return approvalchain.RoleSatisfies(role, scope.RoleNames()...)
	}), approvers
}
