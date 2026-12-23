package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/features"
)

// companyPosSettings are the company's till rules from Settings → POS (the
// manual discount cap of each till tier); the defaults without a repository.
func (s *DefaultService) companyPosSettings(ctx context.Context, tenantID, companyID string) (possettings.Settings, error) {
	if s.CompositeService == nil {
		return possettings.Defaults, nil
	}
	return possettings.Read(ctx, s.Repo(), tenantID, companyID)
}

// giftCardsFeatureFlag switches gift cards at the till and as a tender.
const giftCardsFeatureFlag = "pos_gift_cards"

// returnsFeatureFlag switches returns at the till (Settings → POS "Returns").
const returnsFeatureFlag = "pos_returns"

// discountsFeatureFlag switches manual discounts at the till (Settings → POS
// "Discounts and offers").
const discountsFeatureFlag = "pos_discounts"

// checkDiscountsAllowed refuses a manual till discount when the company turned
// discounts off: the till hides the control, and a crafted request must not
// get past it.
func checkDiscountsAllowed(ctx context.Context, manualDiscount float64) error {
	if manualDiscount <= 0 || features.CompanyFlagEnabled(ctx, discountsFeatureFlag) {
		return nil
	}
	return apperr.Validation("This shop does not give discounts at the till.").
		WithDetails(map[string]any{"reason": "discounts_off"})
}

// tenderLabels name a tender class in a refusal.
var tenderLabels = map[tender.Class]string{
	tender.Cash: "cash", tender.Card: "card", tender.GiftCard: "gift cards",
	tender.StoreCredit: "store credit", tender.Account: "charging the customer's account",
}

// checkAcceptedTenders refuses a sale paid with a tender the company turned
// off in Settings → POS: a payment method, or gift cards (the till's gift-card
// feature, pos_gift_cards). A sale a till took cash or a card for while it was
// offline is booked and audited: the money is in the drawer or on its way. The
// other tenders cannot be taken offline.
func (s *DefaultService) checkAcceptedTenders(ctx context.Context, p saleParams) error {
	if len(p.Tenders) == 0 {
		return nil
	}
	rules, err := s.companyPosSettings(ctx, p.TenantID, p.CompanyID)
	if err != nil {
		return err
	}
	for _, t := range p.Tenders {
		class := tender.Classify(t.Method)
		accepted := rules.TenderAccepted(string(class))
		if class == tender.GiftCard {
			accepted = features.CompanyFlagEnabled(ctx, giftCardsFeatureFlag)
		}
		// A wallet counts as a card; a shop that takes no cards may still offer wallets.
		if tender.IsMobile(t.Method) && rules.OfferMobilePayment {
			accepted = true
		}
		if !accepted && p.QueuedAt != nil && (class == tender.Cash || class == tender.Card) {
			s.WriteAudit(ctx, "offline_sale_tender_kept", p.SaleID, map[string]any{
				"tenant_id": p.TenantID, "company_id": p.CompanyID, "register_id": p.RegisterID, "session_id": p.SessionID,
				"method": t.Method, "amount": t.Amount, "queued_at": p.QueuedAt,
			})
			accepted = true
		}
		if !accepted {
			return apperr.Validation("This shop does not take " + tenderLabels[class] + ".").
				WithDetails(map[string]any{"reason": "tender_not_accepted", "method": t.Method})
		}
	}
	return nil
}
