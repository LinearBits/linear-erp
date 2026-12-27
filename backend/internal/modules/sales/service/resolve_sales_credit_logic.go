package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

const salesCreditCheckLogicKey = "sales.credit_check"

type salesCreditCheckResult struct {
	Approved        bool
	LimitRemaining  float64
	RejectionReason string
	UsedLogic       bool
}

func evaluateSalesCreditCheck(
	ctx context.Context,
	customerID string,
	orderTotal, creditLimit, openBalance float64,
	riskTier string,
) salesCreditCheckResult {
	limitExceeded := exceedsLimit(openBalance+orderTotal, creditLimit, money.MaxDecimals)
	fallback := salesCreditCheckResult{
		Approved:       !limitExceeded,
		LimitRemaining: creditLimit - openBalance - orderTotal,
	}
	if limitExceeded {
		fallback.LimitRemaining = 0
		fallback.RejectionReason = "Order exceeds available credit"
	}

	if riskTier == "" {
		riskTier = "medium"
	}

	r := logicinvoke.Resolve(ctx, salesCreditCheckLogicKey, map[string]any{
		"customer_id":      customerID,
		"order_total":      orderTotal,
		"credit_limit":     creditLimit,
		"open_balance":     max(0, openBalance),
		"available_credit": creditLimit - openBalance,
		"risk_tier":        riskTier,
	}, logicinvoke.Options{RequireFeatureFlag: true})
	if !r.UsedLogic || r.Error != "" || len(r.Output) == 0 {
		// Engine unavailable or errored: enforce the conservative balance check.
		return fallback
	}

	out := salesCreditCheckResult{
		Approved:       !limitExceeded,
		LimitRemaining: creditLimit - openBalance - orderTotal,
		UsedLogic:      true,
	}
	if v, ok := logicinvoke.BoolOutput(r.Output, "approved"); ok {
		out.Approved = v
	}
	if v, ok := logicinvoke.FloatOutput(r.Output, "limit_remaining"); ok && (v != 0 || !out.Approved) {
		out.LimitRemaining = v
	}
	if reason := trimLogicString(r.Output["rejection_reason"]); reason != "" {
		out.RejectionReason = reason
	}
	return out
}

func customerCreditRiskTier(customerType string, openBalance, creditLimit float64) string {
	t := strings.ToLower(strings.TrimSpace(customerType))
	if t == "high_risk" || t == "delinquent" {
		return "high"
	}
	if creditLimit > 0 && openBalance/creditLimit >= 0.85 {
		return "high"
	}
	if t == "wholesale" || t == "preferred" {
		return "low"
	}
	return "medium"
}
