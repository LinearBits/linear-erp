package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const entityTipEntry = "TipEntry"

// Tip entry statuses (the tips module owns the entity and pays entries out).
const (
	tipStatusUnpaid = "unpaid"
	tipStatusPaid   = "paid"
	tipStatusVoided = "voided"
)

// saleTipTenderMethod is the tender the tip was taken in: cash when any cash was
// kept in the drawer, else card, else the sale's first recorded tender.
func saleTipTenderMethod(p saleParams) string {
	if p.CashNet.IsPositive() {
		return "cash"
	}
	if p.CardNet.IsPositive() {
		return "card"
	}
	for _, t := range p.Tenders {
		if t.Amount.IsPositive() {
			return t.Method
		}
	}
	return strings.TrimSpace(strings.ToLower(p.PaymentMethod))
}

const tipsGuardPolicyLogicKey = "tips.guard_policy"

// checkSaleTip asks the company's own tips.guard_policy rule about the sale's
// tip before anything is written; the tips module asks the same rule when the
// tip is paid out. The platform's table is an example and holds no tip back. A
// sale taken offline was paid with its tip already, so it is booked as it was.
func (s *DefaultService) checkSaleTip(ctx context.Context, p saleParams) error {
	if !p.TipAmount.IsPositive() || p.QueuedAt != nil || !ownRule(ctx, tipsGuardPolicyLogicKey) {
		return nil
	}
	pct := 0.0
	if p.Total.IsPositive() {
		pct = p.TipAmount.Mul(decimal.NewFromInt(100)).Div(p.Total).InexactFloat64()
	}
	r, ok := logicinvoke.ResolveOptional(ctx, tipsGuardPolicyLogicKey, map[string]any{
		"operation":     "checkout",
		"tip_amount":    p.TipAmount.InexactFloat64(),
		"sale_total":    p.Total.InexactFloat64(),
		"tip_pct":       pct,
		"payout_amount": 0.0,
	})
	if !ok || r.Error != "" || !r.Source.Own() {
		return nil
	}
	because := ""
	if reason := ruleWords(trimLogicString(r.Output["reason"])); reason != "" {
		because = ": " + reason
	}
	refuse := func(err error) error { return logicinvoke.Refused(ctx, tipsGuardPolicyLogicKey, err) }
	if allowed, answered := logicinvoke.BoolOutput(r.Output, "allowed"); answered && !allowed {
		return refuse(apperr.Validation("This tip cannot be taken" + because + ". Enter a smaller tip."))
	}
	if most, named := logicinvoke.FloatOutput(r.Output, "max_tip_pct"); named && pct > most+discountPctEpsilon {
		return refuse(apperr.Validation(fmt.Sprintf("The tip is %s%% of the sale and at most %s%% is taken. Enter a smaller tip.", percentText(pct), percentText(most))))
	}
	needs, _ := logicinvoke.BoolOutput(r.Output, "requires_approval")
	if needs && !(parkedOrderGuard{auth: s.auth}).posManager(ctx) {
		return refuse(apperr.Forbidden("This tip needs a supervisor or a manager" + because + ". Enter a smaller tip, or let one of them complete the sale."))
	}
	return nil
}

// recordSaleTip books the sale's tip as an unpaid TipEntry owed to the
// cashier inside the sale transaction; payoutTips pays it out later. The tip
// is not revenue: it is excluded from Total but included in the tenders and
// in the drawer's expected cash. A tip nobody is owed cannot be paid out, so a
// tipped sale needs a cashier. Idempotent per sale so a resumed checkout
// records it once.
func (s *DefaultService) recordSaleTip(ctx context.Context, repo plugincaps.CRUDPort, p saleParams) error {
	if !p.TipAmount.IsPositive() {
		return nil
	}
	cashierID := strings.TrimSpace(p.CashierID)
	if cashierID == "" {
		return apperr.Validation("a sale with a tip needs a cashier (the tip is owed to the cashier of the sale's session)")
	}
	existing, _, err := repo.List(ctx, entityTipEntry, map[string]any{
		"tenant_id":  p.TenantID,
		"company_id": p.CompanyID,
		"sale_id":    p.SaleID,
	}, 1, 0)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.tip.lookup_failed", "sales.service", "record_tip", err)
	}
	if len(existing) > 0 {
		return nil
	}
	row := map[string]any{
		"id":             uuid.New().String(),
		"tenant_id":      p.TenantID,
		"company_id":     p.CompanyID,
		"sale_id":        p.SaleID,
		"name":           "Tip " + p.InvoiceNumber,
		"status":         tipStatusUnpaid,
		"employee_id":    cashierID,
		"amount":         p.TipAmount.InexactFloat64(),
		"currency":       p.Currency,
		"payment_method": saleTipTenderMethod(p),
		// The company's calendar day, as the tips report filters it.
		"tip_date": p.Now.In(companyLocation(ctx, repo, p.CompanyID)).Format("2006-01-02"),
	}
	if p.SessionID != "" {
		row["cashier_session_id"] = p.SessionID
	}
	if _, err := createRecord(ctx, repo, entityTipEntry, row); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.tip.create_failed", "sales.service", "record_tip", err)
	}
	return nil
}

// voidSaleTips marks the tip entries of a voided sale as voided (the tip is
// refunded with the sale's tenders and the sale journal's reversal clears
// tips payable). The entries are locked so a concurrent payout cannot pay a
// tip being voided; a tip already paid out stops the void, since the
// employee has the money.
func (s *DefaultService) voidSaleTips(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID, saleID, voidedBy, reason string) error {
	rows, _, err := repo.ListForUpdate(ctx, entityTipEntry, map[string]any{
		"tenant_id":  tenantID,
		"company_id": companyID,
		"sale_id":    saleID,
	}, 10, 0)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.tip.void_lookup_failed", "sales.service", "void_tip", err)
	}
	for _, row := range rows {
		id, _ := row["id"].(string)
		if id == "" {
			continue
		}
		if conv.ToBool(row["voided"]) {
			continue
		}
		if strings.EqualFold(conv.AsString(row["status"]), tipStatusPaid) {
			return apperr.Conflict("the sale's tip was already paid out to the employee, so the sale cannot be voided; process a return instead")
		}
		patch := map[string]any{
			"voided":      true,
			"voided_at":   time.Now().UTC(),
			"status":      tipStatusVoided,
			"void_reason": reason,
		}
		if voidedBy != "" {
			patch["voided_by_id"] = voidedBy
		}
		if _, err := updateRecord(ctx, repo, entityTipEntry, row, patch); err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "sales.tip.void_failed", "sales.service", "void_tip", err)
		}
	}
	return nil
}
