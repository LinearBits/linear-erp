package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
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
//
// Rules the company published (sales.discount_approval, pos.overring.policy and
// pricing.min_price_guard) hold a Discount within the limit too, and an
// administrator's, who has no limit: they are told the role and decide.
func (s *DefaultService) enforceSaleDiscountAuthority(
	ctx context.Context,
	serverSubtotal float64,
	p saleParams,
	effectiveDiscount float64,
	verifiedPromotionDiscount float64,
	floorBreaches []minPriceBreach,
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
	// over-rejecting privileged operators whose limit row may be unmapped. Only a
	// rule the company published can hold their Discount.
	role := tenant.PolicyRole(tenant.EffectiveRole(ctx, "cashier"))
	unlimited := tenant.IsTenantAdminRole(role) || strings.EqualFold(strings.TrimSpace(role), "setup_admin")
	if unlimited {
		floorBreaches = ownMinPriceBreaches(floorBreaches)
		if len(floorBreaches) == 0 && !ownRule(ctx, posOverringPolicyLogicKey) && !ownRule(ctx, salesDiscountApprovalLogicKey) {
			return "", nil
		}
	}

	// The company's cap for the caller's till tier (Settings → POS) replaces
	// the role's built-in cap.
	posRules, err := s.companyPosSettings(ctx, p.TenantID, p.CompanyID)
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(
			ctx, "sales.discount.pos_settings_failed", "sales.service", "check_discount_limits", err,
		)
	}
	limits := plugincaps.RoleLimits{MaxDiscountPercent: 100}
	if !unlimited {
		// Resolve the caller's role limit. CheckPermissionWithLimits also re-asserts the
		// sale:create permission (already enforced by the function registry) using the
		// caller's enriched base role.
		limits, err = s.auth.CheckPermissionWithLimits(ctx, "sale", plugincaps.ActionCreate)
		if err != nil {
			return "", logging.LogInfraErrorAndReturn(
				ctx, "sales.discount.permission_check_failed", "sales.service", "check_discount_limits", err,
			)
		}
		limits.MaxDiscountPercent = limits.DiscountCap(posRules.DiscountCap)
	}

	discountPct := math.Max(effectiveDiscount/serverSubtotal*100, maxLinePct)
	// Within the role's Discount cap (the cap's amount rounded to the
	// currency's minor units).
	overLimit := !unlimited && !(withinDiscountCap(p, serverSubtotal, effectiveDiscount, limits.MaxDiscountPercent) &&
		maxLinePct <= limits.MaxDiscountPercent+discountPctEpsilon)

	// rules are those that may have held the sale, by key.
	var rules []string
	// A line below its product's minimum price always needs a manager.
	why := minPriceBreachTexts(floorBreaches, "would sell below its minimum price; it needs approval")
	if len(ownMinPriceBreaches(floorBreaches)) > 0 {
		rules = append(rules, minPriceGuardLogicKey)
	}
	if holds := overringHolds(ctx, p, posRules, effectiveDiscount); len(holds) > 0 {
		why, rules = append(why, holds...), append(rules, posOverringPolicyLogicKey)
	}
	if effectiveDiscount > 0 {
		// Over the cap: the tenant's published discount-approval logic may
		// approve it; otherwise a manager approves this sale's manual discount
		// with an approval token bound to the session and the amount.
		reason, held := discountRuleHold(ctx, limits, role, discountPct, p.Total.InexactFloat64(), overLimit)
		if held {
			rules = append(rules, salesDiscountApprovalLogicKey)
		}
		switch {
		case reason != "":
			why = append(why, reason)
		case !held || len(why) > 0:
		case overLimit:
			why = append(why, fmt.Sprintf("a %s%% discount is over your %s%% limit; it needs approval",
				percentText(discountPct), percentText(limits.MaxDiscountPercent)))
		default:
			why = append(why, discountNeedsManager)
		}
	}
	if len(why) == 0 {
		return "", nil
	}
	approvedBy, err = s.consumeDiscountApproval(ctx, p, posRules, serverSubtotal, effectiveDiscount, discountPct, strings.Join(why, ". "))
	if p.Objections != nil && apperr.IsClientStatus(err) && !overLimit && len(ownMinPriceBreaches(floorBreaches)) == len(floorBreaches) {
		// Neither the role's limit nor a product's minimum price is broken, and
		// the till could not ask the company's rules before it took the money.
		var refusal *apperr.AppError
		errors.As(logicinvoke.Refused(ctx, rules[0], apperr.Forbidden(strings.Join(why, ". "))), &refusal)
		*p.Objections = append(*p.Objections, objectionOf(refusal))
		return "", nil
	}
	if len(rules) > 0 && p.DiscountApprovalToken == "" {
		err = logicinvoke.Refused(ctx, rules[0], err)
	}
	return approvedBy, err
}

// discountNeedsManager is said when a company's rule holds a discount and
// gives no reason.
const discountNeedsManager = "a manager has to approve this discount"

// discountRuleHold asks sales.discount_approval about a manual discount, for
// each role the caller holds: one role it lets go is enough. The platform's
// table is written for a discount over the role's limit, so within the limit
// only a table the company published is asked. held is whether somebody else has
// to approve the discount, and reason what the company's table says about it.
func discountRuleHold(ctx context.Context, limits plugincaps.RoleLimits, role string, pct, total float64, overLimit bool) (reason string, held bool) {
	if !overLimit && !ownRule(ctx, salesDiscountApprovalLogicKey) {
		return "", false
	}
	ctx = plugincaps.WithDiscountLimit(ctx, limits.MaxDiscountPercent)
	for _, role := range limits.RolesOr(role) {
		verdict := EvaluateSalesDiscountApprovalStrict(ctx, pct, tenant.PolicyRole(role), total)
		if !verdict.Own && !overLimit || verdict.AutoApprove && !verdict.RequiresManager {
			return "", false
		}
		if verdict.Own && reason == "" {
			reason = ruleWords(verdict.RejectionReason)
		}
	}
	return reason, true
}

// overringHolds asks pos.overring.policy about what the cashier took off by
// hand: the new prices typed on lines, and every other discount. A company
// without a table of its own has its limit on price cuts (Settings → POS), once
// it saved one; any other discount answers to the role's limit alone.
func overringHolds(ctx context.Context, p saleParams, posRules possettings.Settings, manual float64) []string {
	if !ownRule(ctx, posOverringPolicyLogicKey) && !posRules.PriceOverridePinSaved {
		return nil
	}
	var priceCut float64
	for _, item := range p.Items {
		if item.PriceOverride {
			priceCut += item.DiscountTotal.InexactFloat64()
		}
	}
	priceCut = saleRound(p, math.Max(0, math.Min(priceCut, manual)))
	ctx = possettings.WithContext(ctx, posRules)
	var out []string
	for _, step := range []struct {
		operation, needsManager string
		amount                  float64
		limited                 bool
	}{
		{"price_override", "a manager has to approve this price", priceCut, posRules.PriceOverridePinSaved},
		{"discount", discountNeedsManager, saleRound(p, manual-priceCut), false},
	} {
		if step.amount <= 0 {
			continue
		}
		policy := EvaluatePOSOverringPolicy(ctx, step.amount, "", step.operation)
		if policy.RequiresManagerPin && (policy.Own || step.limited) {
			out = append(out, cmp.Or(ruleWords(policy.RejectionReason), step.needsManager))
		}
	}
	return out
}

// percentText writes a percentage as people do: 50, 12.5, 33.33.
func percentText(pct float64) string {
	return strconv.FormatFloat(math.Round(pct*100)/100, 'f', -1, 64)
}

// discountPctEpsilon absorbs float noise when a percentage meets a cap exactly.
const discountPctEpsilon = 1e-6

// maxManualLineDiscountPct is the largest manual line discount as a
// percentage of its line's gross amount.
func maxManualLineDiscountPct(gross, disc []float64) float64 {
	var out float64
	for i := range gross {
		if i >= len(disc) || gross[i] <= 0 {
			continue
		}
		if disc[i] > 0 {
			out = math.Max(out, disc[i]/gross[i]*100)
		}
	}
	return out
}

// withinDiscountCap reports whether a discount is at most capPct of the
// subtotal, both in minor units of the sale currency.
func withinDiscountCap(p saleParams, subtotal, discount, capPct float64) bool {
	return saleMinor(p, discount) <= saleMinor(p, subtotal*capPct/100)
}

// saleLinesBelowMinPrice finds the lines that, after every discount on them,
// are below quantity × the product's floor, in minor units, or at a price the
// company's own rule does not allow (minPriceCheck: the pricing.min_price_guard
// rule, else the product's min_price).
func saleLinesBelowMinPrice(ctx context.Context, p saleParams, lines []saleReconcileLine, lineDiscounts []float64) []minPriceBreach {
	var out []minPriceBreach
	for i, line := range lines {
		if line.qty <= 0 {
			continue
		}
		net := line.gross - lineDiscounts[i]
		check := minPriceCheck(ctx, line.product.ID, line.product.MinPrice, net/line.qty, line.qty)
		if check.breached(net, line.qty, func(v float64) int64 { return saleMinor(p, v) }) {
			out = append(out, minPriceBreach{product: line.product.Name, reason: check.reason, own: check.own})
		}
	}
	return out
}

// consumeDiscountApproval spends the manager's approval of a manual discount
// the cashier may not give alone, and says why when there is none. The
// approver must be someone else whose own discount cap covers the discount.
func (s *DefaultService) consumeDiscountApproval(ctx context.Context, p saleParams, posRules possettings.Settings, subtotal, amount, pct float64, why string) (string, error) {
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
		return "", refuse("approval_required", why)
	}
	denied := fmt.Sprintf("the approver's discount limit does not cover %s%%", percentText(pct))
	claims, err := s.approveTillAction(ctx, p.DiscountApprovalToken, p.TenantID, p.CompanyID, approval.Binding{
		Action:          approval.ActionApplyDiscount,
		ResourceID:      p.SessionID,
		Amount:          &amount,
		AmountRequired:  true,
		AmountTolerance: saleFromMinor(p, 1),
	}, tillApprovalPolicy{
		resource: "sale", action: plugincaps.ActionCreate, reference: fmt.Sprintf("Discount of %s%%", percentText(pct)),
		selfMessage: "you cannot approve your own discount", deniedMessage: denied,
		refuse: func(msg string) error { return refuse("approval_refused", msg) },
		check: func(limits plugincaps.RoleLimits) error {
			maximum := limits.DiscountCap(posRules.DiscountCap)
			if !withinDiscountCap(p, subtotal, amount, maximum) || pct > maximum+discountPctEpsilon {
				return refuse("approval_refused", denied)
			}
			return nil
		},
	})
	if err != nil {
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
