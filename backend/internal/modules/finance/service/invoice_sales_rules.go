package service

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The rules a company writes for its till and its sales orders decide on a
// sales invoice raised on its own too, asked with the same facts. Only its own
// ones do: under the platform's examples such an invoice keeps to the checks
// of Settings > Sales & CRM and to its products' minimum prices.
const (
	taxDetermineRateLogicKey      = "tax.determine_rate"
	salesCreditCheckLogicKey      = "sales.credit_check"
	minPriceGuardLogicKey         = "pricing.min_price_guard"
	salesDiscountApprovalLogicKey = "sales.discount_approval"
)

// ownRule reports whether the company or its workspace wrote the rule that
// runs under key. One that cannot be read counts as none, as a rule that
// cannot run does.
func ownRule(ctx context.Context, key string) bool {
	own, err := runner.Own(ctx, key)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "finance.company_rule.read_failed", logging.ErrorAttr(err),
			slog.String("logic_key", key))
	}
	return own
}

// ruleSays reports whether text is one of the texts the company's own rule
// answers or compares with.
func ruleSays(ctx context.Context, key, text string) bool {
	texts, err := runner.OwnTexts(ctx, key)
	return err == nil && slices.ContainsFunc(texts, func(own string) bool { return strings.TrimSpace(own) == text })
}

// storeInvoiceDecisions keeps on the invoice which of the company's own rules
// decided on it (raw_payload.logic_applied). A draft is priced anew each time,
// so what the tax rule said about an earlier price goes.
func storeInvoiceDecisions(doc map[string]any, decisions []logicinvoke.Decision) {
	before := logicinvoke.DecisionsFromPayload(doc["raw_payload"])
	kept := slices.DeleteFunc(slices.Clone(before), func(d logicinvoke.Decision) bool { return d.Key == taxDetermineRateLogicKey })
	kept = logicinvoke.MergeDecisions(kept, decisions...)
	if slices.Equal(before, kept) {
		return
	}
	payload := maps.Clone(invoicePayload(doc))
	if payload == nil {
		payload = map[string]any{}
	}
	payload[logicinvoke.DecisionsField] = kept
	doc["raw_payload"] = payload
}

// ruleReason is a rule's reason as part of a sentence.
func ruleReason(out map[string]any, field string) string {
	reason, _ := logicinvoke.StringOutput(out, field)
	return ruleWords(reason)
}

func ruleWords(reason string) string {
	return strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(reason), "_", " "), ".")
}

// exact is a worked out number free of float noise. A rule compares digit by
// digit: to it, 3.3 / 3 is less than a minimum price of 1.1.
func exact(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// askCreditRule puts an invoice to the company's sales.credit_check rule, in
// the company's currency. ok is false when the rule cannot answer.
func askCreditRule(ctx context.Context, customer map[string]any, total, limit, owed float64) (approved bool, reason string, ok bool) {
	r, ok := logicinvoke.ResolveOptional(ctx, salesCreditCheckLogicKey, map[string]any{
		"customer_id":      conv.AsString(customer["id"]),
		"order_total":      total,
		"credit_limit":     limit,
		"open_balance":     math.Max(0, owed),
		"available_credit": exact(limit - owed),
		"risk_tier":        creditRiskTier(conv.AsString(customer["customer_type"]), owed, limit),
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return false, "", false
	}
	approved, ok = logicinvoke.BoolOutput(r.Output, "approved")
	return approved, ruleReason(r.Output, "rejection_reason"), ok
}

// creditRiskTier is the customer's risk as sales orders and the till give it
// to the credit rule.
func creditRiskTier(customerType string, owed, limit float64) string {
	switch kind := strings.ToLower(strings.TrimSpace(customerType)); {
	case kind == "high_risk", kind == "delinquent", owed/limit >= 0.85:
		return "high"
	case kind == "wholesale", kind == "preferred":
		return "low"
	}
	return "medium"
}

// askMinPriceRule asks the company's pricing.min_price_guard rule about one
// line. floor is the least a unit may go for: what the rule names, none when it
// allows the price without naming any, else the product's own minimum. refused
// is set when the rule does not allow the price whatever the floor.
func askMinPriceRule(ctx context.Context, productID string, productMin, unitPrice, quantity float64) (floor float64, refused bool, reason string) {
	r, ok := logicinvoke.ResolveOptional(ctx, minPriceGuardLogicKey, map[string]any{
		"product_id":  productID,
		"min_price":   productMin,
		"final_price": exact(math.Max(0, unitPrice)),
		"quantity":    quantity,
	})
	if !ok || r.Error != "" || !r.UsedLogic {
		return productMin, false, ""
	}
	allowed, answered := logicinvoke.BoolOutput(r.Output, "allowed")
	floor, _ = logicinvoke.FloatOutput(r.Output, "floor_price")
	if floor <= 0 {
		floor, _ = logicinvoke.FloatOutput(r.Output, "min_price")
		// The rule hands its input through: the product's minimum among the
		// answers is what it was asked with, not a floor it names.
		if named := floor > 0 && floor != productMin; !named {
			if floor = productMin; answered && allowed {
				floor = 0
			}
		}
	}
	if reason = ruleReason(r.Output, "reason"); reason == "below min price" {
		reason = ""
	}
	return floor, answered && !allowed, reason
}

// checkSalesInvoiceDiscount runs when a sales invoice raised on its own is
// issued in a company with a sales.discount_approval rule of its own, which is
// asked about any discount, as at the till. Where the rule asks for a manager,
// one whose discount limit covers the discount has to issue the invoice. An
// invoice the app makes by itself repeats a discount somebody gave before.
func (s *DefaultService) checkSalesInvoiceDiscount(ctx context.Context, doc map[string]any, kind invoicekind.Kind) error {
	if kind != invoicekind.Sales || strings.TrimSpace(conv.AsString(doc["sales_order_id"])) != "" ||
		strings.TrimSpace(conv.AsString(doc["sale_id"])) != "" || tenant.FromContext(ctx).UserID == "" || s.authz == nil {
		return nil
	}
	var gross, given, steepest float64
	for _, item := range conv.ExtractItems(doc["items"]) {
		line, _ := item.(map[string]any)
		lineGross := packs.Gross(line)
		discount := conv.ToFloat64(line["discount"])
		if strings.EqualFold(strings.TrimSpace(conv.AsString(line["discount_type"])), "percent") {
			discount = lineGross * discount / 100
		}
		gross += lineGross
		if lineGross > 0 && discount > 0 {
			given += discount
			steepest = math.Max(steepest, discount/lineGross*100)
		}
	}
	given += math.Max(0, conv.ToFloat64(doc["discount"]))
	if gross <= 0 || given <= 0 || !ownRule(ctx, salesDiscountApprovalLogicKey) {
		return nil
	}
	resolved, err := tenant.ResolveScope(ctx, conv.AsString(doc["tenant_id"]), conv.AsString(doc["company_id"]))
	if err != nil {
		return err
	}
	limits, err := s.invoiceRoleLimits(ctx)
	if err != nil {
		return err
	}
	rules, err := possettings.Read(ctx, s.Repo(), resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return err
	}
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return err
	}
	limit, d := limits.DiscountCap(rules.DiscountCap), money.Decimals(documentCurrency(doc, base))
	covered := money.ToMinor(given, d) <= money.ToMinor(gross*limit/100, d) && steepest <= limit+discountLimitEpsilon
	if covered && callerIsManager(ctx) {
		return nil
	}
	total, err := s.approvalAmount(ctx, resolved.TenantID, resolved.CompanyID, conv.AsString(doc["currency"]),
		conv.ToFloat64(doc["total"]), conv.ToFloat64(doc["exchange_rate"]), "The invoice")
	if err != nil {
		return err
	}
	pct := exact(math.Max(given/gross*100, steepest))
	var reason string
	ctx = plugincaps.WithDiscountLimit(ctx, limit)
	policy := pluginkit.SalesPolicyFromRegistry(s.deps.Registry)
	for _, role := range limits.RolesOr(tenant.EffectiveRole(ctx, "")) {
		verdict := policy.EvaluateDiscountApproval(ctx, pct, tenant.PolicyRole(role), total)
		// Without the Sales app, or when the rule cannot run, nothing holds it.
		if !verdict.UsedLogic || verdict.AutoApprove && !verdict.RequiresManager {
			return nil
		}
		reason = cmp.Or(reason, ruleWords(verdict.RejectionReason))
	}
	if covered {
		return logicinvoke.Refused(ctx, salesDiscountApprovalLogicKey, apperr.Validation(fmt.Sprintf(
			"This invoice needs a manager: %s. Save it as a draft for a manager to issue, or raise a sales order",
			cmp.Or(reason, "a "+percentText(pct)+"% discount has to be approved"))))
	}
	if reason != "" {
		reason = ": " + reason
	}
	return logicinvoke.Refused(ctx, salesDiscountApprovalLogicKey, apperr.Validation(fmt.Sprintf(
		"This invoice needs a manager or administrator whose discount limit covers %s%%, and yours is %s%%%s. Save it as a draft for them to issue, or raise a sales order",
		percentText(pct), percentText(limit), reason)))
}

// managerLevel is the role rank (rolelevel) from which a user counts as the
// manager a rule asks for.
const managerLevel = 3

func callerIsManager(ctx context.Context) bool {
	return rolelevel.AssignmentLevel(tenant.PolicyRole(tenant.EffectiveRole(ctx, ""))) <= managerLevel
}

// discountLimitEpsilon absorbs float noise when a line's discount meets the
// limit exactly.
const discountLimitEpsilon = 1e-6

// percentText writes a percentage as people do: 50, 12.5, 33.33.
func percentText(pct float64) string {
	return strconv.FormatFloat(math.Round(pct*100)/100, 'f', -1, 64)
}

// invoiceRoleLimits are the limits of the roles that let the caller write
// invoices. Someone another app raises the invoice for may have no such role,
// and then no limit of their own covers a discount.
func (s *DefaultService) invoiceRoleLimits(ctx context.Context) (plugincaps.RoleLimits, error) {
	ctx = plugincaps.WithSilentPermissionCheck(ctx)
	limits, err := s.authz.CheckPermissionWithLimits(ctx, "invoice", plugincaps.ActionEdit)
	if apperr.IsForbidden(err) {
		limits, err = s.authz.CheckPermissionWithLimits(ctx, "invoice", plugincaps.ActionCreate)
	}
	if err != nil && !apperr.IsForbidden(err) {
		return limits, err
	}
	return limits, nil
}
