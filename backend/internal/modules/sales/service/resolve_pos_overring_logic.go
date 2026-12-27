package service

import (
	"context"
	"fmt"
	"strconv"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const posOverringPolicyLogicKey = "pos.overring.policy"

type posOverringPolicyResult struct {
	RequiresManagerPin bool
	RejectionReason    string
	UsedLogic          bool
	// Own is set when a rule the company published answered.
	Own bool
}

// EvaluatePOSOverringPolicy runs pos.overring.policy via the logic engine (table/graph with JSON fallback).
func EvaluatePOSOverringPolicy(
	ctx context.Context,
	amount float64,
	cashierRole, operation string,
) posOverringPolicyResult {
	ctx, span := observability.StartServiceSpan(ctx, "service.EvaluatePOSOverringPolicy")
	defer span.End()
	if cashierRole == "" {
		cashierRole = tenant.EffectiveRole(ctx, "cashier")
	}
	// A till session's role is its PIN tier marker; the rules name ERP roles.
	cashierRole = tenant.PolicyRole(cashierRole)
	if operation == "" {
		operation = "price_override"
	}

	// The company's void limits (Settings → POS), attached by the caller.
	rules := possettings.FromContext(ctx)
	r := logicinvoke.Resolve(ctx, posOverringPolicyLogicKey, map[string]any{
		"amount":                    amount,
		"cashier_role":              cashierRole,
		"operation":                 operation,
		"void_pin_above_cashier":    rules.VoidPinAboveCashier,
		"void_pin_above_supervisor": rules.VoidPinAboveSupervisor,
		"price_override_pin_above":  rules.PriceOverridePinAbove,
	}, logicinvoke.Options{RequireFeatureFlag: true})
	if !r.UsedLogic {
		// Without a rule the same limits apply.
		return voidLimitPolicy(rules, amount, cashierRole, operation)
	}
	if r.Error != "" || len(r.Output) == 0 {
		// Logic engine was configured but errored — require manager PIN to fail safe.
		return posOverringPolicyResult{UsedLogic: true, RequiresManagerPin: true}
	}

	out := posOverringPolicyResult{UsedLogic: true, Own: r.Source.Own()}
	if v, ok := r.Output["requires_manager_pin"].(bool); ok {
		out.RequiresManagerPin = v
	}
	if reason := trimLogicString(r.Output["rejection_reason"]); reason != "" {
		out.RejectionReason = reason
	}
	return out
}

// voidLimitPolicy is the Settings → POS rule without a published one: a
// cashier (or supervisor) voiding a sale of more than their limit, or a
// cashier cutting a price by more than the price-override limit, needs a
// manager's PIN.
func voidLimitPolicy(rules possettings.Settings, amount float64, role, operation string) posOverringPolicyResult {
	limit := -1.0
	switch {
	case operation == "void" && role == "cashier":
		limit = rules.VoidPinAboveCashier
	case operation == "void" && role == "supervisor":
		limit = rules.VoidPinAboveSupervisor
	case operation == "price_override" && role == "cashier":
		limit = rules.PriceOverridePinAbove
	}
	if limit < 0 || amount-limit <= 1e-6 {
		return posOverringPolicyResult{}
	}
	return posOverringPolicyResult{
		RequiresManagerPin: true,
		RejectionReason:    fmt.Sprintf("Manager PIN required above %s", strconv.FormatFloat(limit, 'f', -1, 64)),
	}
}
