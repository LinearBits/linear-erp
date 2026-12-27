package service

import (
	"context"
	"fmt"
	"maps"
	"math"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// recordPriceChange writes a price history row when a product patch changes
// its selling price or cost price. It runs inside the update's transaction, so
// the history row exists exactly when the change is saved.
func (s *DefaultService) recordPriceChange(ctx context.Context, id string, data map[string]any) error {
	return s.recordPriceChangeOf(ctx, "Product", id, data)
}

// recordVariantPriceChange does the same for a variant's own price and cost,
// on its product's history with the variant named.
func (s *DefaultService) recordVariantPriceChange(ctx context.Context, id string, data map[string]any) error {
	return s.recordPriceChangeOf(ctx, "ProductVariant", id, data)
}

func (s *DefaultService) recordPriceChangeOf(ctx context.Context, entity, id string, data map[string]any) error {
	_, hasPrice := data["price"]
	_, hasCost := data["cost_price"]
	if !hasPrice && !hasCost {
		return nil
	}
	stored, err := s.repo.Get(ctx, entity, id)
	if err != nil {
		return err
	}
	oldPrice, oldCost := conv.ToFloat64(stored["price"]), conv.ToFloat64(stored["cost_price"])
	newPrice, newCost := oldPrice, oldCost
	if hasPrice {
		newPrice = conv.ToFloat64(data["price"])
	}
	if hasCost {
		newCost = conv.ToFloat64(data["cost_price"])
	}
	if samePrice(oldPrice, newPrice) && samePrice(oldCost, newCost) {
		return nil
	}
	productID, variantID := id, ""
	if entity == "ProductVariant" {
		productID, variantID = conv.AsString(stored["product_id"]), id
	}
	change := map[string]any{
		"product_id":     productID,
		"old_price":      oldPrice,
		"new_price":      newPrice,
		"old_cost_price": oldCost,
		"new_cost_price": newCost,
		"old_margin":     marginPercent(oldPrice, oldCost),
		"new_margin":     marginPercent(newPrice, newCost),
	}
	if variantID != "" {
		change["variant_id"] = variantID
	}
	row := maps.Clone(change)
	maps.Copy(row, map[string]any{
		"tenant_id":    stored["tenant_id"],
		"company_id":   stored["company_id"],
		"price":        newPrice,
		"changed_by":   tenant.FromContext(ctx).UserID,
		"effective_at": time.Now(),
	})
	if _, err := s.repo.Create(ctx, "PriceHistory", row); err != nil {
		return err
	}
	// A workflow can follow price changes (notify, request a review) without
	// diffing product.updated, whose payload holds only the saved row.
	change["name"] = stored["name"]
	change["sku"] = stored["sku"]
	lowest, err := s.lowestPrice(ctx, stored, productID, data)
	if err != nil {
		return err
	}
	change["min_price"] = lowest
	return s.publish.PublishEventTx(ctx, events.ProductPriceChanged,
		conv.AsString(stored["tenant_id"]), conv.AsString(stored["company_id"]), productID, change)
}

// lowestPrice is the lowest price set on the product, 0 without one. A variant
// has none of its own.
func (s *DefaultService) lowestPrice(ctx context.Context, stored map[string]any, productID string, data map[string]any) (float64, error) {
	if conv.AsString(stored["id"]) == productID {
		if lowest, changed := data["min_price"]; changed {
			return conv.ToFloat64(lowest), nil
		}
		return conv.ToFloat64(stored["min_price"]), nil
	}
	product, err := s.repo.Get(ctx, "Product", productID)
	if err != nil {
		return 0, fmt.Errorf("read the product of a variant: %w", err)
	}
	return conv.ToFloat64(product["min_price"]), nil
}

// samePrice compares at the stored precision, numeric(14,4).
func samePrice(a, b float64) bool {
	return math.Abs(a-b) < 0.00005
}

// maxMarginPercent keeps a margin within its numeric(14,4) column: a price of
// 0.01 against a cost in the millions is a loss far below -100%.
const maxMarginPercent = 9_999_999

// marginPercent is the gross margin on the selling price, 0 when unpriced.
func marginPercent(price, cost float64) float64 {
	if price == 0 {
		return 0
	}
	m := money.Round((price-cost)/price*100, 2) // a percent, to two decimals
	return math.Max(-maxMarginPercent, math.Min(maxMarginPercent, m))
}
