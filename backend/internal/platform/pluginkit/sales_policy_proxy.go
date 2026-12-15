package pluginkit

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// SalesPolicyFromRegistry returns a SalesPolicyPort that resolves
// CapSalesPolicy through registry on every call. The policy results carry no
// error, so a failed resolve fails closed: manager approval is required and
// the return or checkout is rejected with the resolve error as the reason.
func SalesPolicyFromRegistry(registry ServiceRegistry) plugincaps.SalesPolicyPort {
	return &salesPolicyProxy{resolve: NewPort(registry, SalesPolicyCapability).Resolve}
}

type salesPolicyProxy struct {
	resolve func(context.Context) (plugincaps.SalesPolicyPort, error)
}

func (p *salesPolicyProxy) EvaluateDiscountApproval(ctx context.Context, discountPct float64, role string, saleTotal float64) plugincaps.DiscountApprovalResult {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.DiscountApprovalResult{RequiresManager: true, RejectionReason: err.Error()}
	}
	return port.EvaluateDiscountApproval(ctx, discountPct, role, saleTotal)
}

func (p *salesPolicyProxy) EvaluateOverringPolicy(ctx context.Context, amount float64, cashierRole, operation string) plugincaps.OverringPolicyResult {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.OverringPolicyResult{RequiresManagerPin: true, RejectionReason: err.Error()}
	}
	return port.EvaluateOverringPolicy(ctx, amount, cashierRole, operation)
}

func (p *salesPolicyProxy) EvaluateReturnPolicy(ctx context.Context, saleAgeDays int, reason string, itemCount int, returnValue float64) plugincaps.ReturnPolicyResult {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.ReturnPolicyResult{Allowed: false, RejectionReason: err.Error()}
	}
	return port.EvaluateReturnPolicy(ctx, saleAgeDays, reason, itemCount, returnValue)
}

func (p *salesPolicyProxy) EvaluateCheckoutValidate(ctx context.Context, itemCount int, cartTotal float64, paymentMethod string, amountReceived float64, customerID string) plugincaps.CheckoutValidateResult {
	port, err := p.resolve(ctx)
	if err != nil {
		return plugincaps.CheckoutValidateResult{Valid: false, RejectionReason: err.Error()}
	}
	return port.EvaluateCheckoutValidate(ctx, itemCount, cartTotal, paymentMethod, amountReceived, customerID)
}

var _ plugincaps.SalesPolicyPort = (*salesPolicyProxy)(nil)
