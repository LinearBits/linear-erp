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
	usedLogic        bool
}

// evaluateRmaEligibility evaluates rma.eligibility_policy when an RMA request
// is submitted.
func evaluateRmaEligibility(ctx context.Context, data map[string]any, itemCount int) (rmaEligibilityResult, error) {
	days := conv.ToFloat64(data["days_since_purchase"])
	if days <= 0 {
		if purchasedAt := conv.ToTime(data["purchase_date"]); !purchasedAt.IsZero() {
			if d := time.Since(purchasedAt).Hours() / 24; d > 0 {
				days = d
			}
		}
	}
	if days < 0 {
		days = 0
	}
	r, ok := logicinvoke.ResolveOptional(ctx, rmaEligibilityPolicyLogicKey, map[string]any{
		"days_since_purchase": days,
		"item_count":          float64(max(itemCount, 1)),
		"total_amount":        max(conv.ToFloat64(data["total_amount"]), 0),
		"reason_code":         strings.ToLower(strings.TrimSpace(conv.AsString(data["reason_code"]))),
		"item_condition":      strings.ToLower(strings.TrimSpace(conv.AsString(data["item_condition"]))),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return rmaEligibilityResult{}, nil
	}
	out := rmaEligibilityResult{usedLogic: true}
	if allowed, found := logicinvoke.BoolOutput(r.Output, "allowed"); found && !allowed {
		reason, _ := logicinvoke.StringOutput(r.Output, "reason")
		if reason == "" {
			return out, apperr.Validation("RMA request is not eligible under company return policy")
		}
		return out, apperr.Validation(fmt.Sprintf("RMA request is not eligible under company return policy (%s)", strings.ReplaceAll(reason, "_", " ")))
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
