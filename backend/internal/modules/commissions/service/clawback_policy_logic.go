package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const commissionsClawbackPolicyLogicKey = "commissions.clawback_policy"

type clawbackPolicyResult struct {
	allowed   bool
	pct       float64
	reason    string
	usedLogic bool
}

func evaluateCommissionClawbackPolicy(ctx context.Context, daysSinceSale int, alreadyPaid bool, returnReason string, returnAmount float64) clawbackPolicyResult {
	r, ok := logicinvoke.ResolveOptional(ctx, commissionsClawbackPolicyLogicKey, map[string]any{
		"days_since_sale": float64(max(daysSinceSale, 0)),
		"already_paid":    alreadyPaid,
		"return_reason":   strings.ToLower(strings.TrimSpace(returnReason)),
		"return_amount":   max(returnAmount, 0),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return clawbackPolicyResult{allowed: true, pct: 100}
	}
	out := clawbackPolicyResult{allowed: true, pct: 100, usedLogic: true}
	if v, found := logicinvoke.BoolOutput(r.Output, "clawback_allowed"); found {
		out.allowed = v
	}
	if pct, found := logicinvoke.FloatOutput(r.Output, "clawback_pct"); found && pct >= 0 && pct <= 100 {
		out.pct = pct
	}
	if reason, found := logicinvoke.StringOutput(r.Output, "reason"); found {
		out.reason = reason
	}
	return out
}

func clawbackReturnContext(ctx context.Context, crudPort plugincaps.CRUDPort, saleID string, ret map[string]any, fallbackReason string, now time.Time) (int, string, error) {
	returnReason := strings.TrimSpace(crud.Stringify(ret["reason"]))
	if returnReason == "" {
		returnReason = fallbackReason
	}
	daysSinceSale := 0
	sale, err := crudPort.Get(ctx, "Sale", saleID)
	if err != nil && !apperr.IsNotFound(err) {
		return 0, "", fmt.Errorf("read the sale of a return: %w", err)
	}
	if err == nil && sale != nil {
		saleAt := firstNonZeroTime(sale["sale_date"], sale["created_at"])
		retAt := firstNonZeroTime(ret["completed_at"], ret["return_date"], ret["created_at"])
		if retAt.IsZero() {
			retAt = now
		}
		if !saleAt.IsZero() && retAt.After(saleAt) {
			daysSinceSale = int(retAt.Sub(saleAt).Hours() / 24)
		}
	}
	return daysSinceSale, returnReason, nil
}

func firstNonZeroTime(values ...any) time.Time {
	for _, v := range values {
		if t := conv.ToTime(v); !t.IsZero() {
			return t
		}
	}
	return time.Time{}
}
