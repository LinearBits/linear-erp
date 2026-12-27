package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const overringRuleKey = "pos.overring.policy"

func registerPosPolicyFunctions(registry *functions.Registry, svc Service) {
	functions.RegisterTyped(registry, "evaluateOverringPolicy", func(ctx context.Context, req struct {
		Amount      float64 `json:"amount"`
		CashierRole string  `json:"cashier_role"`
		Operation   string  `json:"operation"`
	},
	) (any, error) {
		result := svc.SalesPolicy().EvaluateOverringPolicy(possettings.WithContext(ctx, previewPosSettings(ctx, svc)), req.Amount, req.CashierRole, req.Operation)
		answer := map[string]any{
			"requires_manager_pin": result.RequiresManagerPin,
			"rejection_reason":     result.RejectionReason,
			"used_logic":           result.UsedLogic,
		}
		if result.Own {
			answer["rule"], answer["rule_title"] = overringRuleKey, runner.Title(overringRuleKey)
		}
		return answer, nil
	}, functions.WithPermission("pos", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "evaluateDiscountApproval", func(ctx context.Context, req struct {
		DiscountPct float64 `json:"discount_pct"`
		Role        string  `json:"role"`
		SaleTotal   float64 `json:"sale_total"`
	},
	) (any, error) {
		result := svc.SalesPolicy().EvaluateDiscountApproval(withPreviewDiscountLimit(ctx, svc), req.DiscountPct, req.Role, req.SaleTotal)
		return map[string]any{
			"requires_manager": result.RequiresManager,
			"auto_approve":     result.AutoApprove,
			"rejection_reason": result.RejectionReason,
			"used_logic":       result.UsedLogic,
		}, nil
	}, functions.WithPermission("pos", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "evaluatePosReturnPolicy", func(ctx context.Context, req struct {
		SaleAgeDays int     `json:"sale_age_days"`
		Reason      string  `json:"reason"`
		ItemCount   int     `json:"item_count"`
		ReturnValue float64 `json:"return_value"`
	},
	) (any, error) {
		result := svc.SalesPolicy().EvaluateReturnPolicy(possettings.WithContext(ctx, previewPosSettings(ctx, svc)), req.SaleAgeDays, req.Reason, req.ItemCount, req.ReturnValue)
		// The fallback SalesPolicy returns RestockingFeePct = -1 (sentinel for "no
		// policy configured"); never leak the negative sentinel to the client.
		feePct := result.RestockingFeePct
		if feePct < 0 {
			feePct = 0
		}
		return map[string]any{
			"allowed":            result.Allowed,
			"restocking_fee_pct": feePct,
			"rejection_reason":   result.RejectionReason,
			"used_logic":         result.UsedLogic,
		}, nil
	}, functions.WithPermission("pos", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "evaluatePosCheckoutValidate", func(ctx context.Context, req struct {
		ItemCount      int     `json:"item_count"`
		CartTotal      float64 `json:"cart_total"`
		PaymentMethod  string  `json:"payment_method"`
		AmountReceived float64 `json:"amount_received"`
		CustomerID     string  `json:"customer_id"`
		// Channel is "web" for an online order; PaymentAmounts is what each
		// payment method pays, net of change.
		Channel        string             `json:"channel"`
		PaymentAmounts map[string]float64 `json:"payment_amounts"`
	},
	) (any, error) {
		result := svc.SalesPolicy().EvaluateCheckoutValidate(
			plugincaps.WithCheckoutPayments(ctx, plugincaps.CheckoutPayments{Channel: req.Channel, Amounts: req.PaymentAmounts}),
			req.ItemCount,
			req.CartTotal,
			req.PaymentMethod,
			req.AmountReceived,
			req.CustomerID,
		)
		return map[string]any{
			"valid":            result.Valid,
			"rejection_reason": result.RejectionReason,
			"used_logic":       result.UsedLogic,
		}, nil
	}, functions.WithPermission("pos", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "evaluatePosSessionOpenPolicy", func(ctx context.Context, req struct {
		RegisterID   string  `json:"register_id"`
		CashierID    string  `json:"cashier_id"`
		CashierRole  string  `json:"cashier_role"`
		OpeningFloat float64 `json:"opening_float"`
	},
	) (any, error) {
		result := EvaluatePOSSessionOpenPolicy(
			ctx,
			req.RegisterID,
			req.CashierID,
			req.CashierRole,
			req.OpeningFloat,
			previewPosSettings(ctx, svc),
		)
		return map[string]any{
			"allowed":          result.Allowed,
			"require_manager":  result.RequireManager,
			"rejection_reason": result.RejectionReason,
			"used_logic":       result.UsedLogic,
		}, nil
	}, functions.WithPermission("pos", plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "evaluatePosSessionClosePolicy", func(ctx context.Context, req struct {
		SessionID        string  `json:"session_id"`
		CountedCash      float64 `json:"counted_cash"`
		ExpectedCash     float64 `json:"expected_cash"`
		RecountConfirmed bool    `json:"recount_confirmed"`
		Forced           bool    `json:"forced"`
	},
	) (any, error) {
		result := EvaluatePOSSessionClosePolicy(ctx, req.SessionID, req.CountedCash, req.ExpectedCash, previewPosSettings(ctx, svc),
			posSessionCloseAttempt{recountConfirmed: req.RecountConfirmed, forced: req.Forced})
		return map[string]any{
			"variance_action":  result.VarianceAction,
			"require_recount":  result.RequireRecount,
			"rejection_reason": result.RejectionReason,
			"used_logic":       result.UsedLogic,
		}, nil
	}, functions.WithPermission("pos", plugincaps.ActionView), functions.WithReadOnly())
}

// previewPosSettings are the caller company's POS settings for a policy
// preview, so the preview runs the rule with the inputs a real open or close
// gives it; the defaults when they cannot be read.
func previewPosSettings(ctx context.Context, svc Service) posSettings {
	if d, ok := svc.(*DefaultService); ok {
		if rules, err := d.posSettingsFor(ctx, ""); err == nil {
			return rules
		}
	}
	return defaultPosSettings
}

// withPreviewDiscountLimit adds the limit the sale will hold the caller's
// discount to. A limit that cannot be read is left out.
func withPreviewDiscountLimit(ctx context.Context, svc Service) context.Context {
	d, ok := svc.(*DefaultService)
	if !ok || d.authz == nil {
		return ctx
	}
	if tenant.IsTenantAdminRole(tenant.PolicyRole(tenant.EffectiveRole(ctx, ""))) {
		return plugincaps.WithDiscountLimit(ctx, 100)
	}
	limits, err := d.authz.CheckPermissionWithLimits(plugincaps.WithSilentPermissionCheck(ctx), "sale", plugincaps.ActionCreate)
	if err != nil {
		return ctx
	}
	return plugincaps.WithDiscountLimit(ctx, limits.DiscountCap(previewPosSettings(ctx, svc).DiscountCap))
}
