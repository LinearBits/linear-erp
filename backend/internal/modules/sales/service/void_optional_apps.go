package service

import (
	"context"
	"errors"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// A gift cards or loyalty app that is off for the company resolves to
// ErrCapabilityUnavailable. A void skips that app's step when the sale has
// nothing of it to give back, and refuses, naming the app, when it has:
// skipping would keep the customer's card value or points.

func appIsOff(err error) bool {
	return errors.Is(err, plugincaps.ErrCapabilityUnavailable)
}

// saleChargedGiftCards reports whether a gift card paid part of the sale:
// a gift card tender (any spelling the tender rules know) or a redemption in
// the sale's payment details.
func saleChargedGiftCards(sale map[string]any, tenders []voidTender) bool {
	for _, t := range tenders {
		if isGiftCardTenderMethod(t.Method) {
			return true
		}
	}
	return len(saleGiftCardRedemptions(sale)) > 0
}

// saleRedeemedPoints reports whether loyalty points paid part of the sale.
func saleRedeemedPoints(sale map[string]any, tenders []voidTender) bool {
	for _, t := range tenders {
		if isLoyaltyTenderMethod(t.Method) {
			return true
		}
	}
	return saleLoyaltyPointsRedeemed(sale) > 0
}

func voidNeedsApp(app string) error {
	return apperr.Conflict("This sale used " + strings.ToLower(app) + ". Turn the " + app + " app back on to void it.").
		WithDetails(map[string]any{"reason": "app_off", "app": app})
}

// saleSoldGiftCards reports whether a line of the sale sold gift card value:
// an open-value card line or a gift card product.
func saleSoldGiftCards(ctx context.Context, repo plugincaps.CRUDPort, sale map[string]any, tenantID, companyID string) (bool, error) {
	var ids []string
	for _, item := range priceListLineItems(sale) {
		if conv.ToBool(item["is_gift_card"]) || strings.EqualFold(conv.AsString(item["sku"]), systemGiftCardSKU) {
			return true, nil
		}
		if id := strings.TrimSpace(conv.AsString(item["product_id"])); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 || repo == nil {
		return false, nil
	}
	products, err := listScopedByIDs[types.Product](ctx, repo, "Product", tenantID, companyID, ids)
	if err != nil {
		return false, err
	}
	for _, product := range products {
		if isGiftCardProduct(product) {
			return true, nil
		}
	}
	return false, nil
}
