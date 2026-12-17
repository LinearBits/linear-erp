package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const rmaEligibilityPolicyLogicKey = "rma.eligibility_policy"

type rmaEligibilityResult struct {
	restockingFeePct float64
	autoApprove      bool
	resolution       string
	reason           string
	usedLogic        bool
}

// evaluateRmaEligibility evaluates rma.eligibility_policy for standalone callers
// without preloaded RmaItem rows.
func evaluateRmaEligibility(ctx context.Context, data map[string]any, itemCount int) (rmaEligibilityResult, error) {
	return (&Service{}).evaluateRmaEligibilityWithItems(ctx, data, nil, itemCount)
}

func (s *Service) currentTime(ctx context.Context) time.Time {
	if s != nil && s.deps.Clock != nil {
		return s.deps.Now(ctx)
	}
	return time.Now()
}

func rmaDaysSincePurchase(now time.Time, data, raw map[string]any) float64 {
	days := conv.ToFloat64(data["days_since_purchase"])
	if days <= 0 && raw != nil {
		days = conv.ToFloat64(raw["days_since_purchase"])
	}
	if days <= 0 {
		purchasedAt := conv.ToTime(data["purchase_date"])
		if purchasedAt.IsZero() && raw != nil {
			purchasedAt = conv.ToTime(raw["purchase_date"])
		}
		if !purchasedAt.IsZero() {
			if d := now.Sub(purchasedAt).Hours() / 24; d > 0 {
				days = d
			}
		}
	}
	if days < 0 {
		return 0
	}
	return days
}

// rmaConditionRank orders RmaItem conditions so a more restrictive inspection
// condition ("damaged" or "opened") is not masked by a sibling "new" item.
func rmaConditionRank(cond string) int {
	switch cond {
	case "damaged":
		return 4
	case "opened":
		return 3
	case "defective":
		return 2
	case "new":
		return 1
	default:
		return 0
	}
}

func summarizeRmaItemsForPolicy(data, raw map[string]any, items []map[string]any, fallbackCount int) (int, float64, string) {
	count := len(items)
	if count == 0 {
		count = max(fallbackCount, 1)
	}
	totalAmount := conv.ToFloat64(data["total_amount"])
	if totalAmount <= 0 && len(items) > 0 {
		var sum float64
		for _, item := range items {
			line := conv.ToFloat64(item["line_total"])
			if line <= 0 {
				qty := conv.ToFloat64(item["quantity"])
				if qty <= 0 {
					qty = 1
				}
				line = qty * conv.ToFloat64(item["unit_price"])
			}
			if line > 0 {
				sum += line
			}
		}
		totalAmount = sum
	}
	if totalAmount < 0 {
		totalAmount = 0
	}

	condition := strings.ToLower(strings.TrimSpace(conv.AsString(data["item_condition"])))
	if condition == "" && raw != nil {
		condition = strings.ToLower(strings.TrimSpace(conv.AsString(raw["item_condition"])))
	}
	if condition == "" {
		bestRank := 0
		for _, item := range items {
			c := strings.ToLower(strings.TrimSpace(conv.AsString(item["condition"])))
			if rank := rmaConditionRank(c); rank > bestRank {
				bestRank = rank
				condition = c
			}
		}
	}
	return count, totalAmount, condition
}

func resolveRmaReasonCode(data, raw map[string]any, itemCondition string) string {
	code := strings.ToLower(strings.TrimSpace(conv.AsString(data["reason_code"])))
	if code == "" && raw != nil {
		code = strings.ToLower(strings.TrimSpace(conv.AsString(raw["reason_code"])))
	}
	if code != "" {
		return code
	}
	reasonText := strings.ToLower(strings.TrimSpace(conv.AsString(data["reason"])))
	if strings.Contains(reasonText, "defect") || itemCondition == "defective" {
		return "defective"
	}
	return ""
}

// evaluateRmaEligibilityWithItems evaluates rma.eligibility_policy when an RMA
// request is submitted, deriving item_condition, total_amount, and reason_code
// fallbacks from the request's RmaItem lines and reason text when absent on the
// header.
func (s *Service) evaluateRmaEligibilityWithItems(ctx context.Context, data map[string]any, items []map[string]any, fallbackCount int) (rmaEligibilityResult, error) {
	if data == nil {
		return rmaEligibilityResult{}, nil
	}
	raw, _ := conv.JSONObject(data["raw_payload"])
	days := rmaDaysSincePurchase(s.currentTime(ctx), data, raw)
	itemCount, totalAmount, itemCondition := summarizeRmaItemsForPolicy(data, raw, items, fallbackCount)
	reasonCode := resolveRmaReasonCode(data, raw, itemCondition)

	r, ok := logicinvoke.ResolveOptional(ctx, rmaEligibilityPolicyLogicKey, map[string]any{
		"days_since_purchase": days,
		"item_count":          float64(itemCount),
		"total_amount":        totalAmount,
		"reason_code":         reasonCode,
		"item_condition":      itemCondition,
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return rmaEligibilityResult{}, nil
	}
	out := rmaEligibilityResult{usedLogic: true}
	reason, _ := logicinvoke.StringOutput(r.Output, "reason")
	out.reason = strings.TrimSpace(reason)
	if allowed, found := logicinvoke.BoolOutput(r.Output, "allowed"); found && !allowed {
		if out.reason == "" {
			return out, apperr.Validation("RMA request is not eligible under company return policy")
		}
		return out, apperr.Validation(fmt.Sprintf("RMA request is not eligible under company return policy (%s)", strings.ReplaceAll(out.reason, "_", " ")))
	}
	if feePct, found := logicinvoke.FloatOutput(r.Output, "restocking_fee_pct"); found && feePct >= 0 {
		out.restockingFeePct = feePct
	}
	if auto, found := logicinvoke.BoolOutput(r.Output, "auto_approve"); found {
		out.autoApprove = auto
	}
	if res, found := logicinvoke.StringOutput(r.Output, "resolution"); found {
		out.resolution = res
	}
	return out, nil
}
