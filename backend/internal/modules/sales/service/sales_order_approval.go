package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A sales order commits the company to the customer, so confirming one is
// where its exceptions are approved: a line sold below its product's minimum
// price, a discount above the confirming user's discount limit (unless the
// published sales.discount_approval rules approve it), a price or a discount
// that the company's own rules hold, or an order that takes
// the customer past their credit limit. An order with an exception, or one an
// active sales order approval chain covers, is not confirmed: it waits for
// its approval request (status pending_approval), routed like any other
// approval (route.SubmitEntityApproval: the chain, else approval.route, else
// the supervisor and the company administrator). The decision that closes
// the request confirms the order or sends it back to pending
// (applySalesOrderApprovalOutcome).

// salesOrderConfirmGate decides the confirmation of order (the order as the
// update leaves it): it lets it through, or turns it into a request for
// approval by setting patch's status to pending_approval. The business rules
// that decided it (discount approval, minimum price, credit check, approval
// routing) are stored on the order (raw_payload.logic_applied).
func (s *DefaultService) salesOrderConfirmGate(ctx context.Context, order, patch map[string]any) error {
	ctx, decisions := logicinvoke.WithDecisions(ctx)
	defer func() {
		if raw, ok := logicinvoke.PayloadWithDecisions(order["raw_payload"], decisions.List()); ok {
			patch["raw_payload"] = raw
		}
	}()
	if err := s.refuseB2BOrderBelowMinimum(ctx, order); err != nil {
		return err
	}
	id := conv.AsString(order["id"])
	rate, known, err := s.documentRate(ctx, order)
	if err != nil {
		return err
	}
	if !known {
		return apperr.Validation(fmt.Sprintf("no exchange rate is configured for %s; add one under Finance > Exchange Rates before confirming this order",
			strings.ToUpper(strings.TrimSpace(conv.AsString(order["currency"])))))
	}
	total := conv.ToFloat64(order["total"]) * rate
	reasons, err := s.salesOrderApprovalReasons(ctx, order)
	if err != nil {
		return err
	}
	if len(reasons) == 0 {
		chain, err := approvalchain.Match(ctx, s.Repo(), approvalchain.RecordSalesOrder, total)
		if err != nil || chain == nil {
			patch["approval_note"] = nil
			return err
		}
		reasons = []string{"the " + chain.Name + " approval chain approves orders of this amount"}
	}
	scope := tenant.FromContext(ctx)
	routed, err := route.SubmitEntityApproval(ctx, s.Repo(), approvalchain.RecordSalesOrder, id,
		conv.AsString(order["order_number"]), total, scope.Role, conv.AsString(order["created_by_id"]))
	if err != nil {
		return err
	}
	note := "Needs approval: " + strings.Join(reasons, "; ")
	if conv.AsString(routed["status"]) == approvalchain.StatusApproved {
		patch["approval_note"] = "Approved by policy. " + note
		return nil
	}
	patch["status"] = salesOrderPendingApproval
	patch["approval_note"] = note
	return nil
}

// salesOrderApprovalReasons are the order's exceptions, in plain words.
func (s *DefaultService) salesOrderApprovalReasons(ctx context.Context, order map[string]any) ([]string, error) {
	pricing, err := docpricing.CompanyPricing(ctx, s.Repo(), conv.AsString(order["company_id"]), conv.AsString(order["currency"]))
	if err != nil {
		return nil, err
	}
	d := pricing.Decimals
	lines, err := decodeSalesDocumentLines(order["items"])
	if err != nil {
		return nil, err
	}
	var reasons []string
	role := tenant.PolicyRole(tenant.EffectiveRole(ctx, ""))
	// Administrators hold no price or discount limit (as at the till): only a
	// rule the company published holds their orders.
	unlimited := tenant.IsTenantAdminRole(role)
	ownPrices, ownDiscounts := ownRule(ctx, minPriceGuardLogicKey), ownRule(ctx, salesDiscountApprovalLogicKey)
	rate := 1.0
	if !unlimited || ownPrices || ownDiscounts {
		inBase, known, err := s.documentRate(ctx, order)
		if err != nil {
			return nil, err
		}
		if known {
			rate = inBase
		} else if !unlimited {
			return nil, apperr.Validation(fmt.Sprintf("no exchange rate is configured for %s; add one under Finance > Exchange Rates before confirming this order",
				strings.ToUpper(strings.TrimSpace(conv.AsString(order["currency"])))))
		} else {
			ownPrices, ownDiscounts = false, false
		}
	}
	nets, maxLinePct := salesOrderLineNets(lines, conv.ToFloat64(order["discount_amount"]), d)
	if !unlimited || ownPrices {
		belowMin, err := s.salesDocumentLinesBelowMinPrice(ctx, lines, nets, rate, d)
		if err != nil {
			return nil, err
		}
		if unlimited {
			belowMin = ownMinPriceBreaches(belowMin)
		}
		reasons = append(reasons, minPriceBreachTexts(belowMin, "below the minimum price")...)
	}
	if !unlimited || ownDiscounts {
		gross, listLinePct, err := s.salesOrderListGross(ctx, order, lines, rate, d)
		if err != nil {
			return nil, err
		}
		maxLinePct = math.Max(maxLinePct, listLinePct)
		// What the customer pays for the lines: before tax, or with it when
		// prices include tax (the subtotal is then the price less its tax).
		net := conv.ToFloat64(order["subtotal"])
		if pricing.PricesIncludeTax {
			net = conv.ToFloat64(order["total"])
		}
		discount := gross - net
		if money.ToMinor(discount, d) > 0 && gross > 0 {
			limits := plugincaps.RoleLimits{MaxDiscountPercent: 100}
			if !unlimited {
				limits, err = s.auth.CheckPermissionWithLimits(ctx, "salesorder", plugincaps.ActionEdit)
				if err != nil {
					return nil, err
				}
				// The same per-role cap as the till (Settings → POS → Discounts).
				posRules, err := s.companyPosSettings(ctx, tenant.FromContext(ctx).TenantID, conv.AsString(order["company_id"]))
				if err != nil {
					return nil, err
				}
				limits.MaxDiscountPercent = limits.DiscountCap(posRules.DiscountCap)
			}
			// As at the till: the order's discount, or its largest line
			// discount when that is the steeper one.
			pct := math.Max(discount/gross*100, maxLinePct)
			overCap := !unlimited && (money.ToMinor(discount, d) > money.ToMinor(gross*limits.MaxDiscountPercent/100, d) ||
				maxLinePct > limits.MaxDiscountPercent+discountPctEpsilon)
			reason, held := discountRuleHold(ctx, limits, role, pct, conv.ToFloat64(order["total"])*rate, overCap)
			switch {
			case reason != "":
				reasons = append(reasons, reason)
			case held && overCap:
				reasons = append(reasons, fmt.Sprintf("a %s%% discount is above your %s%% limit", percentText(pct), percentText(limits.MaxDiscountPercent)))
			case held:
				reasons = append(reasons, discountNeedsManager)
			}
		}
	}
	settings, err := salessettings.Load(ctx, s.Repo(), conv.AsString(order["company_id"]))
	if err != nil {
		return nil, err
	}
	credit, err := s.salesOrderCreditReason(ctx, order, d)
	if err != nil {
		return nil, err
	}
	overdue, err := s.salesOrderOverdueReason(ctx, order, settings.OverdueHoldDays, time.Now())
	if err != nil {
		return nil, err
	}
	// Settings > Sales & CRM: the order waits for approval, or is refused.
	if settings.CreditLimitAction == salessettings.CreditActionBlock {
		if credit != "" {
			return nil, logicinvoke.Refused(ctx, salesCreditCheckLogicKey, apperr.Validation("This order cannot be confirmed: "+credit))
		}
		if overdue != "" {
			return nil, apperr.Validation("This order cannot be confirmed: " + overdue)
		}
	}
	for _, reason := range []string{credit, overdue} {
		if reason != "" {
			reasons = append(reasons, reason)
		}
	}
	return reasons, nil
}

// salesOrderOverdueReason is set when the company holds orders for
// customers with an invoice more than holdDays past due (0: never).
func (s *DefaultService) salesOrderOverdueReason(ctx context.Context, order map[string]any, holdDays int, now time.Time) (string, error) {
	customerID := strings.TrimSpace(conv.AsString(order["customer_id"]))
	if holdDays <= 0 || customerID == "" {
		return "", nil
	}
	due, err := s.oldestUnpaidDue(ctx, customerID, strings.TrimSpace(conv.AsString(order["company_id"])))
	if err != nil || due.IsZero() || !due.Before(now.AddDate(0, 0, -holdDays)) {
		return "", err
	}
	name := strings.TrimSpace(conv.AsString(order["customer_name"]))
	if name == "" {
		name = "the customer"
	}
	return fmt.Sprintf("%s has an invoice more than %d days overdue", name, holdDays), nil
}

// salesOrderLineNets is each line as the customer pays it: less its own
// discount and its share of the header discount, at the listed price (with
// its tax when prices include tax), like the till's net. maxLinePct is the
// largest line discount as a percentage of its line.
func salesOrderLineNets(lines []salesDocumentLine, headerDiscount float64, d int) (nets []float64, maxLinePct float64) {
	nets = make([]float64, len(lines))
	for i, l := range lines {
		gross := money.Round(l.Quantity*l.UnitPrice, d)
		discount := l.Discount
		if strings.EqualFold(strings.TrimSpace(l.DiscountType), "percent") {
			discount = gross * l.Discount / 100
		}
		discount = math.Max(0, discount)
		nets[i] = money.Round(gross-discount, d)
		if gross > 0 {
			maxLinePct = math.Max(maxLinePct, discount/gross*100)
		}
	}
	if headerDiscount > 0 {
		nets = docpricing.DiscountedNets(nets, money.ToMinor(headerDiscount, d), d)
	}
	return nets, maxLinePct
}

// documentRate is what one unit of a document's currency is worth in the
// company's, which the catalog's prices are in. known is false when the company
// has no rate for that currency.
func (s *DefaultService) documentRate(ctx context.Context, doc map[string]any) (rate float64, known bool, err error) {
	companyID := conv.AsString(doc["company_id"])
	company, err := s.Repo().Get(ctx, "Company", companyID)
	if err != nil {
		return 0, false, err
	}
	base, currency := strings.TrimSpace(conv.AsString(company["currency"])), strings.TrimSpace(conv.AsString(doc["currency"]))
	if currency == "" || strings.EqualFold(currency, base) {
		return 1, true, nil
	}
	if s.financeLookup == nil {
		return 0, false, nil
	}
	rate, _, known, err = s.financeLookup.ExchangeRateOn(ctx, conv.AsString(doc["tenant_id"]), companyID, currency, base, s.companyToday(ctx))
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return 0, false, nil
	}
	return rate, known && rate > 0, err
}

// salesDocumentLinesBelowMinPrice finds the lines that, after every discount
// on them (nets, worth rate each in the company's currency), are below quantity
// × the product's floor, in minor units, or at a price the company's own rule
// does not allow (minPriceCheck).
func (s *DefaultService) salesDocumentLinesBelowMinPrice(ctx context.Context, lines []salesDocumentLine, nets []float64, rate float64, d int) ([]minPriceBreach, error) {
	ids := make([]string, 0, len(lines))
	for _, l := range lines {
		if l.ProductID != "" {
			ids = append(ids, l.ProductID)
		}
	}
	if len(ids) == 0 || s.catalogLookup == nil {
		return nil, nil
	}
	rows, _, err := s.catalogLookup.ListProductRecords(ctx, map[string]any{"id": map[string]any{"$in": ids}}, int32(len(ids)), 0)
	if err != nil {
		return nil, err
	}
	floors := make(map[string]float64, len(rows))
	names := make(map[string]string, len(rows))
	for _, row := range rows {
		floors[conv.AsString(row["id"])] = conv.ToFloat64(row["min_price"])
		names[conv.AsString(row["id"])] = conv.AsString(row["name"])
	}
	var out []minPriceBreach
	for i, l := range lines {
		if l.Quantity <= 0 {
			continue
		}
		net := nets[i] * rate
		check := minPriceCheck(ctx, l.ProductID, floors[l.ProductID], net/l.Quantity, l.Quantity)
		if check.breached(net, l.Quantity, func(v float64) int64 { return money.ToMinor(v, d) }) {
			out = append(out, minPriceBreach{product: cmp.Or(names[l.ProductID], l.ProductName), reason: check.reason, own: check.own})
		}
	}
	return out, nil
}

// pricesTheRuleForbids says, for a document nobody approves (a quotation, goods
// set aside), which of its prices the company's own minimum-price rule does not
// allow, "" when there are none. Without such a rule nothing is checked here:
// the product's minimum is, when the goods are ordered or sold.
func (s *DefaultService) pricesTheRuleForbids(ctx context.Context, doc map[string]any, d int) (string, error) {
	if !ownRule(ctx, minPriceGuardLogicKey) {
		return "", nil
	}
	rate, known, err := s.documentRate(ctx, doc)
	if err != nil || !known {
		return "", err
	}
	lines, err := decodeSalesDocumentLines(doc["items"])
	if err != nil {
		return "", err
	}
	nets, _ := salesOrderLineNets(lines, conv.ToFloat64(doc["discount_amount"]), d)
	breaches, err := s.salesDocumentLinesBelowMinPrice(ctx, lines, nets, rate, d)
	if err != nil {
		return "", err
	}
	return strings.Join(minPriceBreachTexts(ownMinPriceBreaches(breaches), "would sell below its minimum price"), ". "), nil
}

// refuseQuotationPrices stops a quotation from going out with a price the
// company's own minimum-price rule does not allow.
func (s *DefaultService) refuseQuotationPrices(ctx context.Context, quote map[string]any) error {
	pricing, err := docpricing.CompanyPricing(ctx, s.Repo(), conv.AsString(quote["company_id"]), conv.AsString(quote["currency"]))
	if err != nil {
		return err
	}
	forbidden, err := s.pricesTheRuleForbids(ctx, quote, pricing.Decimals)
	if err != nil || forbidden == "" {
		return err
	}
	return logicinvoke.Refused(ctx, minPriceGuardLogicKey,
		apperr.Validation(forbidden+". Change the price before you send the quotation, or raise a sales order, which can be approved.").
			WithDetails(map[string]any{"reason": belowMinPriceCode}))
}

// lockCustomer locks the customer for the rest of the caller's transaction,
// if there is one.
func (s *DefaultService) lockCustomer(ctx context.Context, id string) error {
	if db.TxFromContext(ctx) == nil {
		return nil
	}
	_, _, err := s.Repo().ListForUpdate(ctx, "Customer", map[string]any{"id": id, "__skip_total": true}, 1, 0)
	return err
}

// salesOrderCreditReason is set when the order takes a customer with a credit
// limit past it, through sales.credit_check: what they owe, plus their other
// confirmed orders not invoiced yet (an order's invoice skips the limit, so a
// run of orders each under it would otherwise add up past it), plus this one.
// The customer row is locked so two orders confirmed at once are counted
// one after the other. A rule of the company's own is asked about customers
// without a limit too, and says why in its own words.
func (s *DefaultService) salesOrderCreditReason(ctx context.Context, order map[string]any, d int) (string, error) {
	customerID := conv.AsString(order["customer_id"])
	if customerID == "" || s.customerLookup == nil {
		return "", nil
	}
	if err := s.lockCustomer(ctx, customerID); err != nil {
		return "", err
	}
	customer, err := s.customerLookup.GetCustomer(ctx, customerID)
	if err != nil || customer == nil {
		return "", err
	}
	if !customer.IsActive {
		return "", apperr.Validation("This order cannot be confirmed: the customer is blocked or archived")
	}
	own := ownRule(ctx, salesCreditCheckLogicKey)
	if customer.CreditLimit <= 0 && !own {
		return "", nil
	}
	companyID := conv.AsString(order["company_id"])
	committed, err := s.openSalesOrderTotal(ctx, customerID, companyID, conv.AsString(order["id"]))
	if err != nil {
		return "", err
	}
	rate, known, err := s.documentRate(ctx, order)
	if err != nil {
		return "", err
	}
	if !known {
		return "", apperr.Validation(fmt.Sprintf("no exchange rate is configured for %s; add one under Finance > Exchange Rates before checking credit",
			strings.ToUpper(strings.TrimSpace(conv.AsString(order["currency"])))))
	}
	total := conv.ToFloat64(order["total"]) * rate
	if own {
		if known {
			refusal, ruled, err := s.askOwnCreditRule(ctx, creditQuestion{
				customer: customer, companyID: companyID, amount: total, owes: customer.CreditUsed,
				ordered: committed, withoutLimit: orderCreditWithoutLimit, decimals: d,
			})
			if ruled || err != nil {
				return refusal, err
			}
		}
		if customer.CreditLimit <= 0 {
			return "", nil
		}
	}
	owed := customer.CreditUsed + committed
	check := evaluateSalesCreditCheck(ctx, customerID, total, customer.CreditLimit, owed,
		customerCreditRiskTier(customer.CustomerType, owed, customer.CreditLimit))
	if check.Approved {
		return "", nil
	}
	if committed > 0 {
		return fmt.Sprintf("the order takes %s past their credit limit of %.*f (they owe %.*f and have %.*f on confirmed orders not invoiced yet)",
			customer.Name, d, customer.CreditLimit, d, customer.CreditUsed, d, committed), nil
	}
	return fmt.Sprintf("the order takes %s past their credit limit of %.*f (they owe %.*f)",
		customer.Name, d, customer.CreditLimit, d, customer.CreditUsed), nil
}

// openSalesOrderTotal is what the customer's confirmed orders, other than
// exceptID, will invoice, in the company's currency: credit already promised
// but not yet owed. A missing exchange rate for a foreign-currency order fails
// closed.
func (s *DefaultService) openSalesOrderTotal(ctx context.Context, customerID, companyID, exceptID string) (float64, error) {
	filters := map[string]any{
		"customer_id":          customerID,
		"status":               map[string]any{"$in": []string{salesOrderConfirmed, salesOrderProcessing}},
		"converted_to_invoice": map[string]any{"$ne": true},
		"__fields":             []string{"id", "total", "currency", "company_id", "tenant_id"},
		"__skip_total":         true,
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	const pageSize int32 = 200
	var sum float64
	rates := map[string]float64{}
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.Repo().List(ctx, entitySalesOrder, filters, pageSize, offset)
		if err != nil {
			return 0, err
		}
		for _, row := range rows {
			if conv.AsString(row["id"]) == exceptID {
				continue
			}
			currency := strings.ToUpper(strings.TrimSpace(conv.AsString(row["currency"])))
			rate, found := rates[currency]
			if !found {
				known := false
				if rate, known, err = s.documentRate(ctx, row); err != nil {
					return 0, err
				}
				if !known {
					return 0, apperr.Validation(fmt.Sprintf("no exchange rate is configured for %s on open sales order %s; add one under Finance > Exchange Rates before checking credit",
						currency, conv.AsString(row["id"])))
				}
				rates[currency] = rate
			}
			sum += conv.ToFloat64(row["total"]) * rate
		}
		if int32(len(rows)) < pageSize {
			return sum, nil
		}
	}
}

// applySalesOrderApprovalOutcome moves an order whose approval request just
// closed: approved, it is confirmed; rejected, it goes back to pending with
// the approver's reason. It runs in the transaction that records the
// decision; the request's approvers are the authority.
func (s *DefaultService) applySalesOrderApprovalOutcome(ctx context.Context, orderID, decision, reason string) error {
	port := s.Repo()
	locked, _, err := port.ListForUpdate(ctx, entitySalesOrder, map[string]any{"id": orderID}, 1, 0)
	if err != nil {
		return err
	}
	if len(locked) == 0 {
		return apperr.NotFound(entitySalesOrder, orderID)
	}
	order := locked[0]
	if status := conv.AsString(order["status"]); status != salesOrderPendingApproval {
		return apperr.Conflict(fmt.Sprintf("a %s sales order can no longer be decided", status))
	}
	patch := map[string]any{"status": salesOrderConfirmed, "approval_note": nil}
	if decision != approvalchain.StatusApproved {
		reason = strings.TrimSpace(reason)
		if reason == "" {
			reason = "rejected in the approval request"
		}
		patch = map[string]any{"status": salesOrderPending, "approval_note": "Sent back: " + reason}
	}
	if err := s.salesOrderStockMove(ctx, order, patch, salesOrderPendingApproval, conv.AsString(patch["status"])); err != nil {
		return err
	}
	moved, err := port.Update(ctx, entitySalesOrder, orderID, patch)
	if err != nil {
		return err
	}
	return crud.PublishStatusChange(ctx, entitySalesOrder, orderID, order, moved)
}
