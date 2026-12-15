package plugincaps

import (
	"context"
)

// ---------------------------------------------------------------------------
// sales.policy
// ---------------------------------------------------------------------------

// DiscountApprovalResult mirrors the sales discount-approval policy outcome.
type DiscountApprovalResult struct {
	RequiresManager bool
	AutoApprove     bool
	RejectionReason string
	UsedLogic       bool
}

// OverringPolicyResult mirrors the POS over-ring policy outcome.
type OverringPolicyResult struct {
	RequiresManagerPin bool
	RejectionReason    string
	UsedLogic          bool
}

// ReturnPolicyResult mirrors the POS return policy outcome.
type ReturnPolicyResult struct {
	Allowed          bool
	RestockingFeePct float64
	RejectionReason  string
	UsedLogic        bool
}

// CheckoutValidateResult mirrors the POS checkout validation outcome.
type CheckoutValidateResult struct {
	Valid           bool
	RejectionReason string
	UsedLogic       bool
}

// SalesPolicyPort is the policy-evaluation capability the POS plugin requires.
// The concrete implementation is provided by the sales plugin and delegates to
// its logic engine.
type SalesPolicyPort interface {
	EvaluateDiscountApproval(ctx context.Context, discountPct float64, role string, saleTotal float64) DiscountApprovalResult
	EvaluateOverringPolicy(ctx context.Context, amount float64, cashierRole, operation string) OverringPolicyResult
	EvaluateReturnPolicy(ctx context.Context, saleAgeDays int, reason string, itemCount int, returnValue float64) ReturnPolicyResult
	EvaluateCheckoutValidate(ctx context.Context, itemCount int, cartTotal float64, paymentMethod string, amountReceived float64, customerID string) CheckoutValidateResult
}
