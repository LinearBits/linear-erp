package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// enforceSaleDiscountAuthority caps the sale's Discount by the caller's role limit
// (RoleLimits.MaxDiscountPercent) and, when that cap is exceeded, requires a
// server-validated approval from configured logic, so a cashier with a 10% cap
// cannot submit a 90% Discount.
//
// The effective Discount is the larger of the order-level Discount (p.Discount) and
// the sum of per-line discounts (anti-tamper across both representations), less the
// server-verified promotional discount, measured against the server-derived Subtotal. When that percentage is within the caller's
// role limit the sale proceeds. When it exceeds the limit, the Discount must be
// approved by configured sales.discount_approval logic; the evaluator FAILS CLOSED
// (rejects) when the logic engine is unavailable or no tables are configured, so an
// over-limit Discount is never auto-trusted.
func (s *DefaultService) enforceSaleDiscountAuthority(
	ctx context.Context,
	serverSubtotal float64,
	p saleParams,
	effectiveDiscount float64,
	verifiedPromotionDiscount float64,
	floorBreaches []string,
	maxLinePct float64,
) (approvedBy string, err error) {
	// A non-positive Subtotal cannot carry a meaningful Discount percentage; an
	// item-only validation upstream already rejects empty carts.
	if serverSubtotal <= 0 {
		return "", nil
	}

	// Only the manual part is capped: whatever server-verified promotions cover
	// is authorized by the promotion itself.
	effectiveDiscount = math.Max(0, effectiveDiscount-math.Max(0, verifiedPromotionDiscount))
	if effectiveDiscount <= 0 && len(floorBreaches) == 0 {
		return "", nil
	}
	if err := checkDiscountsAllowed(ctx, effectiveDiscount); err != nil {
		return "", err
	}

	// Tenant-wide/platform operators (platform_admin, tenant_admin, admin, setup_admin)
	// have no Discount cap (their RoleLimits.MaxDiscountPercent is 100), so skip the
	// cap check for them. This keeps cashier/supervisor enforcement intact without
	// over-rejecting privileged operators whose limit row may be unmapped.
	role := tenant.PolicyRole(tenant.EffectiveRole(ctx, "cashier"))
	if tenant.IsTenantAdminRole(role) || strings.EqualFold(strings.TrimSpace(role), "setup_admin") {
		return "", nil
	}

	discountPct := math.Max(effectiveDiscount/serverSubtotal*100, maxLinePct)

	// Resolve the caller's role limit. CheckPermissionWithLimits also re-asserts the
	// sale:create permission (already enforced by the function registry) using the
	// caller's enriched base role.
	limits, err := s.auth.CheckPermissionWithLimits(ctx, "sale", plugincaps.ActionCreate)
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(
			ctx, "sales.discount.permission_check_failed", "sales.service", "check_discount_limits", err,
		)
	}

	// The company's cap for the caller's till tier (Settings → POS) replaces
	// the role's built-in cap.
	posRules, err := s.companyPosSettings(ctx, p.TenantID, p.CompanyID)
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(
			ctx, "sales.discount.pos_settings_failed", "sales.service", "check_discount_limits", err,
		)
	}
	limits.MaxDiscountPercent = posRules.DiscountCap(limits.DiscountTier, limits.MaxDiscountPercent)

	// A line below its product's minimum price always needs a manager.
	if len(floorBreaches) == 0 {
		// Within the role's Discount cap (the cap's amount rounded to the
		// currency's minor units): allowed.
		if withinDiscountCap(p, serverSubtotal, effectiveDiscount, limits.MaxDiscountPercent) && maxLinePct <= limits.MaxDiscountPercent+discountPctEpsilon {
			return "", nil
		}
		// Over the cap: the tenant's published discount-approval logic may
		// approve it; otherwise a manager approves this sale's manual discount
		// with an approval token bound to the session and the amount.
		if EvaluateSalesDiscountApprovalStrict(ctx, discountPct, role, p.Total.InexactFloat64()).AutoApprove {
			return "", nil
		}
	}
	return s.consumeDiscountApproval(ctx, p, posRules, serverSubtotal, effectiveDiscount, discountPct, limits.MaxDiscountPercent, floorBreaches)
}

// discountPctEpsilon absorbs float noise when a percentage meets a cap exactly.
const discountPctEpsilon = 1e-6

// maxManualLineDiscountPct is the largest manual line discount as a
// percentage of its line's gross amount: each line's discount less promoCover,
// the verified promotions and coupon that may be carried in it.
func maxManualLineDiscountPct(gross, disc []float64, promoCover float64) float64 {
	var out float64
	for i := range gross {
		if i >= len(disc) || gross[i] <= 0 {
			continue
		}
		if manual := disc[i] - math.Max(0, promoCover); manual > 0 {
			out = math.Max(out, manual/gross[i]*100)
		}
	}
	return out
}

// withinDiscountCap reports whether a discount is at most capPct of the
// subtotal, both in minor units of the sale currency.
func withinDiscountCap(p saleParams, subtotal, discount, capPct float64) bool {
	return saleMinor(p, discount) <= saleMinor(p, subtotal*capPct/100)
}

// saleLinesBelowMinPrice names the products whose line, after every discount
// on it, is below quantity × the product's floor (minPriceFloor: the
// pricing.min_price_guard rule, else the product's min_price), in minor units.
func saleLinesBelowMinPrice(ctx context.Context, p saleParams, lines []saleReconcileLine, lineDiscounts []float64) []string {
	var out []string
	for i, line := range lines {
		if line.qty <= 0 {
			continue
		}
		net := line.gross - lineDiscounts[i]
		floor := minPriceFloor(ctx, line.product.ID, line.product.MinPrice, net/line.qty, line.qty)
		if floor <= 0 {
			continue
		}
		if saleMinor(p, net) < saleMinor(p, floor*line.qty) {
			out = append(out, line.product.Name)
		}
	}
	return out
}

// consumeDiscountApproval spends the manager's approval of a manual discount
// above the cashier's cap. The approver must be someone else whose own
// discount cap covers the discount.
func (s *DefaultService) consumeDiscountApproval(ctx context.Context, p saleParams, posRules possettings.Settings, subtotal, amount, pct, cap float64, floorBreaches []string) (string, error) {
	amount = saleRound(p, amount)
	details := map[string]any{
		"approval_action": approval.ActionApplyDiscount,
		"resource_id":     p.SessionID,
		"amount":          amount,
		"discount_pct":    math.Round(pct*100) / 100,
	}
	refuse := func(reason, msg string) error {
		out := map[string]any{"reason": reason}
		for k, v := range details {
			out[k] = v
		}
		return apperr.Forbidden(msg).WithDetails(out)
	}
	if p.DiscountApprovalToken == "" {
		if len(floorBreaches) > 0 {
			return "", refuse("approval_required", fmt.Sprintf(
				"%s would sell below its minimum price; it needs approval", strings.Join(floorBreaches, ", ")))
		}
		return "", refuse("approval_required", fmt.Sprintf(
			"a %.2f%% discount is over your %.0f%% limit; it needs approval", pct, cap))
	}
	claims, err := approval.Consume(ctx, p.DiscountApprovalToken, p.TenantID, p.CompanyID, approval.Binding{
		Action:          approval.ActionApplyDiscount,
		ResourceID:      p.SessionID,
		Amount:          &amount,
		AmountRequired:  true,
		AmountTolerance: saleFromMinor(p, 1),
	}, time.Now())
	if errors.Is(err, approval.ErrNonceClaim) {
		return "", err
	}
	if err != nil {
		return "", refuse("approval_refused", approval.RefusalMessage(err))
	}
	if claims.ApproverUserID == tenant.FromContext(ctx).UserID {
		return "", refuse("approval_refused", "you cannot approve your own discount")
	}
	approver, err := plugincaps.RoleLimitsForUser(ctx, s.auth, plugincaps.AuthorizeRequest{
		UserID: claims.ApproverUserID, TenantID: p.TenantID, CompanyID: p.CompanyID,
		Action: plugincaps.ActionCreate, Resource: "sale",
	})
	if err == nil {
		approver.MaxDiscountPercent = posRules.DiscountCap(approver.DiscountTier, approver.MaxDiscountPercent)
	}
	if err != nil || !withinDiscountCap(p, subtotal, amount, approver.MaxDiscountPercent) || pct > approver.MaxDiscountPercent+discountPctEpsilon {
		return "", refuse("approval_refused", fmt.Sprintf("the approver's discount limit does not cover %.2f%%", pct))
	}
	if err := s.recordTillApproval(ctx, claims, fmt.Sprintf("Discount of %.2f%% over the limit", pct)); err != nil {
		return "", err
	}
	logging.LogAuditTrail(ctx, "sales.discount.over_limit_approved", "Sale", p.SaleID, "approve_discount",
		slog.Float64("discount", amount),
		slog.Float64("discount_pct", pct),
		slog.String("session_id", p.SessionID),
		slog.String("approver_user_id", claims.ApproverUserID),
	)
	return claims.ApproverUserID, nil
}
