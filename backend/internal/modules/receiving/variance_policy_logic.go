package receiving

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const receivingVariancePolicyLogicKey = "receiving.variance_policy"

// canApproveReceivingVariance checks whether the caller is authorized to
// approve a variance under receiving.variance_policy.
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

// varianceLine is an order line with what this receipt brings it to.
type varianceLine struct {
	orderLine
	total float64
}

// signedPct is how far the line ends up from its order, in percent of it: below
// zero while it is short.
func (l varianceLine) signedPct() float64 {
	return math.Round((l.total-l.Ordered)/l.Ordered*100*10000) / 10000
}

func varianceLines(lines []receiptLine, poLines []orderLine) []varianceLine {
	batch := make(map[string]float64, len(lines))
	for _, l := range lines {
		batch[l.PurchaseOrderLineID] += l.Quantity
	}
	var out []varianceLine
	for _, l := range poLines {
		if quantity := batch[l.ID]; quantity > 0 && l.Ordered > 0 {
			out = append(out, varianceLine{l, l.Received + quantity})
		}
	}
	return out
}

// checkReceivingVariancePolicy evaluates receiving.variance_policy for every
// purchase-order line being received:
//   - allowed=false or action="reject" refuses the receipt before stock moves;
//   - action="require_approval" leaves an over-receipt to a caller who holds
//     purchaseorder:approve (or an approver role), and a short delivery too when
//     the rule is the company's own; the platform's rule only flags that one;
//   - action="warn" records a non-blocking warning for the receipt response.
//
// aboveSetting is why the company's over-receipt setting (overReceiptPct)
// refuses the receipt, nil when it does not. Only the company's own rule lets a
// line above the setting in.
func checkReceivingVariancePolicy(
	ctx context.Context,
	auth plugincaps.AuthorizationPort,
	lines []receiptLine,
	poLines []orderLine,
	overReceiptPct float64,
	aboveSetting error,
) ([]string, error) {
	var warnings []string
	appendWarning := func(msg, reason string) {
		if reason != "" {
			msg += " (" + reason + ")"
		}
		if msg += "."; !slices.Contains(warnings, msg) {
			warnings = append(warnings, msg)
		}
	}
	letIn := false
	for _, line := range varianceLines(lines, poLines) {
		above := aboveSetting != nil && money.ToMinor(line.total, money.MaxDecimals) > receiptLimit(line.orderLine, overReceiptPct)
		signedPct := line.signedPct()
		r, ran := logicinvoke.ResolveOptional(ctx, receivingVariancePolicyLogicKey, map[string]any{
			"ordered_qty":         line.Ordered,
			"received_qty":        line.total,
			"variance_pct":        math.Abs(signedPct),
			"signed_variance_pct": signedPct,
			"unit_cost":           max(line.UnitCost, 0),
		})
		answered := ran && r.Error == "" && r.UsedLogic
		if above && (!answered || !r.Source.Own()) {
			return nil, aboveSetting
		}
		if !answered {
			continue
		}
		letIn = letIn || above
		allowed, hasAllowed := logicinvoke.BoolOutput(r.Output, "allowed")
		action, _ := logicinvoke.StringOutput(r.Output, "action")
		reason, _ := logicinvoke.StringOutput(r.Output, "reason")
		reasonText := strings.ReplaceAll(strings.TrimSpace(reason), "_", " ")
		because := ""
		if reasonText != "" {
			because = " (" + reasonText + ")"
		}
		if (hasAllowed && !allowed) || strings.EqualFold(action, "reject") {
			return nil, logicinvoke.Refused(ctx, receivingVariancePolicyLogicKey,
				apperr.Validation("goods receipt quantity variance rejected by receiving policy"+because))
		}
		over := line.total > line.Ordered
		switch {
		case strings.EqualFold(action, "require_approval") && (over || r.Source.Own()):
			what := "short delivery"
			if over {
				what = "overage"
			}
			if !canApproveReceivingVariance(ctx, auth) {
				return nil, logicinvoke.Refused(ctx, receivingVariancePolicyLogicKey, apperr.Forbidden(fmt.Sprintf(
					"goods receipt %s requires approval under receiving policy%s. Ask someone who may approve purchase orders to receive it.", what, because)))
			}
			appendWarning("Goods receipt "+what+" approved under receiving policy", reasonText)
		case strings.EqualFold(action, "require_approval"):
			appendWarning("Goods receipt quantity variance flagged for supervisor review", reasonText)
		case strings.EqualFold(action, "warn") && reasonText == "":
			appendWarning("Goods receipt quantity variance exceeds policy warning threshold", "")
		case strings.EqualFold(action, "warn"):
			appendWarning("Goods receipt quantity variance warning", reasonText)
		}
	}
	if aboveSetting != nil && !letIn {
		return nil, aboveSetting
	}
	return warnings, nil
}
