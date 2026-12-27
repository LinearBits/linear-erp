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
	// Own marks the answer of a rule the company wrote.
	Own bool
}

// ReturnPolicyResult mirrors the POS return policy outcome.
type ReturnPolicyResult struct {
	Allowed          bool
	RestockingFeePct float64
	RejectionReason  string
	UsedLogic        bool
	// Own marks the answer of a rule the company wrote.
	Own bool
}

// CheckoutValidateResult mirrors the POS checkout validation outcome.
type CheckoutValidateResult struct {
	Valid           bool
	RejectionReason string
	UsedLogic       bool
}

// CheckoutPayments is where a sale was ordered and how it is paid. The
// checkout rule reads it beside the arguments of EvaluateCheckoutValidate,
// which name one payment method ("split" for several).
type CheckoutPayments struct {
	// Channel is "web" for an order from the online page; empty is the till.
	Channel string
	// Amounts is what each payment method pays, net of change.
	Amounts map[string]float64
}

type checkoutPaymentsKey struct{}

// WithCheckoutPayments attaches payments for EvaluateCheckoutValidate.
func WithCheckoutPayments(ctx context.Context, payments CheckoutPayments) context.Context {
	return context.WithValue(ctx, checkoutPaymentsKey{}, payments)
}

// CheckoutPaymentsFromContext returns what WithCheckoutPayments attached.
func CheckoutPaymentsFromContext(ctx context.Context) CheckoutPayments {
	payments, _ := ctx.Value(checkoutPaymentsKey{}).(CheckoutPayments)
	return payments
}

type discountLimitKey struct{}

// WithDiscountLimit attaches the largest discount percentage the person may
// give without an approval, for EvaluateDiscountApproval.
func WithDiscountLimit(ctx context.Context, pct float64) context.Context {
	return context.WithValue(ctx, discountLimitKey{}, pct)
}

// DiscountLimitFromContext returns what WithDiscountLimit attached.
func DiscountLimitFromContext(ctx context.Context) (pct float64, known bool) {
	pct, known = ctx.Value(discountLimitKey{}).(float64)
	return pct, known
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
