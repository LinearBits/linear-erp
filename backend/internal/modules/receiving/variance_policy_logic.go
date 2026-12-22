package receiving

import (
	"context"
	"fmt"
	"math"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const receivingVariancePolicyLogicKey = "receiving.variance_policy"

// canApproveReceivingVariance checks whether the caller is authorized to
// approve a >25% over-receipt variance under receiving.variance_policy.
func canApproveReceivingVariance(ctx context.Context, auth plugincaps.AuthorizationPort) bool {
	if auth != nil {
		err := auth.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "purchaseorder", plugincaps.ActionApprove)
		if err == nil {
			return true
		}
		if apperr.ToCode(err) != apperr.CodeServiceUnavailable {
			return false
		}
	}
	return tenant.FromContext(ctx).HasRole(func(role string) bool {
		switch strings.ToLower(role) {
		case "tenant_admin", "company_admin", "admin", "owner", "supervisor", "manager":
			return true
		}
		return false
	})
}

// checkReceivingVariancePolicy evaluates receiving.variance_policy for every
// purchase-order line being received:
//   - allowed=false or action="reject" refuses the receipt before stock moves;
//   - action="require_approval" refuses unapproved over-receipts unless the
//     caller holds purchaseorder:approve (or an approver role), while flagging
//     under-receipts / approved overages with a warning;
//   - action="warn" records a non-blocking warning for the receipt response.
func checkReceivingVariancePolicy(
	ctx context.Context,
	auth plugincaps.AuthorizationPort,
	lines []receiptLine,
	poLines []orderLine,
) ([]string, error) {
	if len(lines) == 0 || len(poLines) == 0 {
		return nil, nil
	}
	byID := make(map[string]orderLine, len(poLines))
	for _, l := range poLines {
		byID[l.ID] = l
	}
	totals := make(map[string]float64, len(lines))
	for _, l := range lines {
		totals[l.PurchaseOrderLineID] += l.Quantity
	}
	var warnings []string
	seenWarnings := map[string]bool{}
	appendWarning := func(msg string) {
		if msg == "" || seenWarnings[msg] {
			return
		}
		seenWarnings[msg] = true
		warnings = append(warnings, msg)
	}
	for poLineID, batchQty := range totals {
		poLine, ok := byID[poLineID]
		if !ok || poLine.Ordered <= 0 {
			continue
		}
		totalReceived := poLine.Received + batchQty
		variancePct := 0.0
		if totalReceived > poLine.Ordered {
			variancePct = math.Round((((totalReceived-poLine.Ordered)/poLine.Ordered)*100)*10000) / 10000
		} else if totalReceived < poLine.Ordered {
			variancePct = math.Round(((math.Abs(poLine.Ordered-totalReceived)/poLine.Ordered)*100)*10000) / 10000
		}
		r, ran := logicinvoke.ResolveOptional(ctx, receivingVariancePolicyLogicKey, map[string]any{
			"ordered_qty":  poLine.Ordered,
			"received_qty": totalReceived,
			"variance_pct": variancePct,
			"unit_cost":    max(poLine.UnitCost, 0),
		})
		if !ran || r.Error != "" || !r.UsedLogic {
			continue
		}
		allowed, hasAllowed := logicinvoke.BoolOutput(r.Output, "allowed")
		action, _ := logicinvoke.StringOutput(r.Output, "action")
		reason, _ := logicinvoke.StringOutput(r.Output, "reason")
		reasonText := strings.ReplaceAll(strings.TrimSpace(reason), "_", " ")
		if (hasAllowed && !allowed) || strings.EqualFold(action, "reject") {
			if reasonText == "" {
				return nil, apperr.Validation("goods receipt quantity variance rejected by receiving policy")
			}
			return nil, apperr.Validation(fmt.Sprintf("goods receipt quantity variance rejected by receiving policy (%s)", reasonText))
		}
		switch {
		case strings.EqualFold(action, "require_approval"):
			if totalReceived > poLine.Ordered {
				if !canApproveReceivingVariance(ctx, auth) {
					if reasonText == "" {
						return nil, apperr.Forbidden("goods receipt overage requires approval under receiving policy")
					}
					return nil, apperr.Forbidden(fmt.Sprintf("goods receipt overage requires approval under receiving policy (%s)", reasonText))
				}
				if reasonText == "" {
					appendWarning("Goods receipt overage approved under receiving policy override.")
				} else {
					appendWarning(fmt.Sprintf("Goods receipt overage approved under receiving policy (%s).", reasonText))
				}
			} else {
				if reasonText == "" {
					appendWarning("Goods receipt quantity variance flagged for supervisor review.")
				} else {
					appendWarning(fmt.Sprintf("Goods receipt quantity variance flagged for supervisor review (%s).", reasonText))
				}
			}
		case strings.EqualFold(action, "warn"):
			if reasonText == "" {
				appendWarning("Goods receipt quantity variance exceeds policy warning threshold.")
			} else {
				appendWarning(fmt.Sprintf("Goods receipt quantity variance warning (%s).", reasonText))
			}
		}
	}
	return warnings, nil
}
