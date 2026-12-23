package service

import (
	"context"
	"fmt"
	"math"
	"slices"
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
// published sales.discount_approval rules approve it), or an order that takes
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
	total := conv.ToFloat64(order["total"])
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
	pricing, err := docpricing.CompanyPricing(ctx, s.Repo(), conv.AsString(order["company_id"]), "")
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
	// Administrators hold no price or discount limit (as at the till).
	if !tenant.IsTenantAdminRole(role) {
		nets, maxLinePct := salesOrderLineNets(lines, conv.ToFloat64(order["discount_amount"]), d)
		belowMin, err := s.salesOrderLinesBelowMinPrice(ctx, lines, nets, d)
		if err != nil {
			return nil, err
		}
		if len(belowMin) > 0 {
			reasons = append(reasons, strings.Join(belowMin, ", ")+" below the minimum price")
		}
		gross, listLinePct, err := s.salesOrderListGross(ctx, order, lines, d)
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
			limits, err := s.auth.CheckPermissionWithLimits(ctx, "salesorder", plugincaps.ActionEdit)
			if err != nil {
				return nil, err
			}
			// The same per-role cap as the till (Settings → POS → Discounts).
			posRules, err := s.companyPosSettings(ctx, tenant.FromContext(ctx).TenantID, conv.AsString(order["company_id"]))
			if err != nil {
				return nil, err
			}
			limits.MaxDiscountPercent = limits.DiscountCap(posRules.DiscountCap)
			// As at the till: the order's discount, or its largest line
			// discount when that is the steeper one.
			pct := math.Max(discount/gross*100, maxLinePct)
			overCap := money.ToMinor(discount, d) > money.ToMinor(gross*limits.MaxDiscountPercent/100, d) ||
				maxLinePct > limits.MaxDiscountPercent+discountPctEpsilon
			autoApproved := slices.ContainsFunc(limits.RolesOr(role), func(held string) bool {
				return EvaluateSalesDiscountApprovalStrict(ctx, pct, tenant.PolicyRole(held), conv.ToFloat64(order["total"])).AutoApprove
			})
			if overCap && !autoApproved {
				reasons = append(reasons, fmt.Sprintf("a %s%% discount is above your %s%% limit", percentText(pct), percentText(limits.MaxDiscountPercent)))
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
	for _, reason := range []string{credit, overdue} {
		if reason == "" {
			continue
		}
		// Settings > Sales & CRM: the order waits for approval, or is refused.
		if settings.CreditLimitAction == salessettings.CreditActionBlock {
			return nil, apperr.Validation("This order cannot be confirmed: " + reason)
		}
		reasons = append(reasons, reason)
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
	cutoff := now.AddDate(0, 0, -holdDays)
	companyID := strings.TrimSpace(conv.AsString(order["company_id"]))
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		filter := map[string]any{
			"customer_id": customerID, "invoice_type": "sales", "balance_due": map[string]any{"$gt": 0},
			"__fields": []string{"id", "status", "due_at", "invoice_date", "created_at", "balance_due", "company_id"}, "__skip_total": true,
		}
		if companyID != "" {
			filter["company_id"] = companyID
		}
		rows, _, err := s.Repo().List(ctx, "Invoice", filter, pageSize, offset)
		if err != nil {
			return "", err
		}
		for _, row := range rows {
			switch strings.ToLower(strings.TrimSpace(conv.AsString(row["status"]))) {
			case "draft", "cancelled", "canceled", "voided", "void", "paid":
				continue
			}
			// An invoice without a due date (an on-account till sale) is due
			// on its date, as the customer statement reads it.
			due := conv.ToTime(row["due_at"])
			if due.IsZero() {
				due = conv.ToTime(row["invoice_date"])
			}
			if due.IsZero() {
				due = conv.ToTime(row["created_at"])
			}
			if !due.IsZero() && due.Before(cutoff) {
				name := strings.TrimSpace(conv.AsString(order["customer_name"]))
				if name == "" {
					name = "the customer"
				}
				return fmt.Sprintf("%s has an invoice more than %d days overdue", name, holdDays), nil
			}
		}
		if len(rows) < int(pageSize) {
			return "", nil
		}
	}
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

// salesOrderLinesBelowMinPrice names the products whose line, after every
// discount on it (nets), is below quantity × the product's floor
// (minPriceFloor), in minor units.
func (s *DefaultService) salesOrderLinesBelowMinPrice(ctx context.Context, lines []salesDocumentLine, nets []float64, d int) ([]string, error) {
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
	var out []string
	for i, l := range lines {
		if l.Quantity <= 0 {
			continue
		}
		floor := minPriceFloor(ctx, l.ProductID, floors[l.ProductID], nets[i]/l.Quantity, l.Quantity)
		if floor <= 0 {
			continue
		}
		if money.ToMinor(nets[i], d) < money.ToMinor(floor*l.Quantity, d) {
			out = append(out, names[l.ProductID])
		}
	}
	return out, nil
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
// one after the other.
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
	if customer.CreditLimit <= 0 {
		return "", nil
	}
	committed, err := s.openSalesOrderTotal(ctx, customerID, conv.AsString(order["company_id"]), conv.AsString(order["id"]))
	if err != nil {
		return "", err
	}
	owed := customer.CreditUsed + committed
	total := conv.ToFloat64(order["total"])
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
// exceptID, will invoice: credit already promised but not yet owed.
func (s *DefaultService) openSalesOrderTotal(ctx context.Context, customerID, companyID, exceptID string) (float64, error) {
	filters := map[string]any{
		"customer_id":          customerID,
		"status":               map[string]any{"$in": []string{salesOrderConfirmed, salesOrderProcessing}},
		"converted_to_invoice": map[string]any{"$ne": true},
		"__fields":             []string{"id", "total"},
		"__skip_total":         true,
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	const pageSize int32 = 200
	var sum float64
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.Repo().List(ctx, entitySalesOrder, filters, pageSize, offset)
		if err != nil {
			return 0, err
		}
		for _, row := range rows {
			if conv.AsString(row["id"]) != exceptID {
				sum += conv.ToFloat64(row["total"])
			}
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
