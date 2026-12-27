package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// A product or variant that still holds stock is not deleted or archived:
// its stock would stay on the books under an item nobody can pick any more
// (counts and valuation would list it as an unnamed product). Its stock is
// adjusted, transferred or sold out first, as a warehouse's is.

// refuseWhileStocked refuses removing the product (field product_id) or
// variant (field product_variant_id) id while any warehouse holds stock of it.
func (s *DefaultService) refuseWhileStocked(ctx context.Context, field, id, what string) error {
	if s.inventoryLookup == nil {
		return nil
	}
	rows, _, err := s.inventoryLookup.ListStockLevels(ctx, map[string]any{
		field: id, "quantity_on_hand": map[string]any{"$ne": 0}, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return err
	}
	if len(rows) > 0 {
		return apperr.Conflict("this " + what + " still has stock on hand; adjust or transfer it to zero before removing it")
	}
	return nil
}

// historyEntities are the records that name a product or variant: once one
// does, the item is archived, not deleted (a deleted item's sales, purchases
// and stock moves would point at a row the lists and reports no longer show,
// and its SKU and barcode could be given to a new item).
var historyEntities = []string{"StockMovement", "SaleItem", "PurchaseOrderItem"}

// refuseWhileUsed refuses deleting the product (field product_id) or variant
// (field product_variant_id) id once a sale, purchase or stock move names it.
func (s *DefaultService) refuseWhileUsed(ctx context.Context, field, id, what string) error {
	if s.repo == nil {
		return nil
	}
	for _, entity := range historyEntities {
		rows, err := s.repo.ListData(ctx, entity, map[string]any{field: id, "__skip_total": true}, 1, 0)
		if err != nil {
			return err
		}
		if len(rows) > 0 {
			return apperr.Conflict("this " + what + " is on sales, purchases or stock records; archive it instead of deleting it")
		}
	}
	return s.refuseWhileOnDocuments(ctx, field, id, what)
}

// deleteProductVariants removes a deleted product's variants with it, in the
// same transaction: a variant cannot outlive its product (it would keep its
// SKU and barcode taken, so the product could not be created again).
func (s *DefaultService) deleteProductVariants(ctx context.Context, productID string) error {
	if s.repo == nil {
		return nil
	}
	const page int32 = 200
	for {
		// Variant lists hide the children of archived and deleted products.
		rows, _, err := s.repo.List(ctx, "ProductVariant", map[string]any{
			"product_id": productID, "include_archived": true, "include_archived_products": true, "__skip_total": true,
		}, page, 0)
		if err != nil {
			return err
		}
		for _, row := range rows {
			id := crud.Stringify(row["id"])
			if _, err := s.repo.Delete(ctx, "ProductVariant", id); err != nil {
				return err
			}
			// Whether the product may go was asked about the product.
			if err := crud.PublishDeleted(rulehooks.Settled(ctx), "ProductVariant", id, row); err != nil {
				return err
			}
		}
		if len(rows) < int(page) {
			return nil
		}
	}
}

// refuseVariantOverProductStock refuses a variant for a product whose stock
// is held without one: once a product has variants, inventory moves only its
// variants' stock, so the product's own would be stranded (it could not be
// sold, adjusted or transferred, and would block archiving the product).
func (s *DefaultService) refuseVariantOverProductStock(ctx context.Context, productID string) error {
	if s.inventoryLookup == nil || productID == "" {
		return nil
	}
	rows, _, err := s.inventoryLookup.ListStockLevels(ctx, map[string]any{
		"product_id": productID, "product_variant_id": nil,
		"quantity_on_hand": map[string]any{"$ne": 0}, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return err
	}
	if len(rows) > 0 {
		return apperr.Conflict("this product has stock on hand that is not on a variant; adjust it to zero before adding variants, then receive or adjust the stock onto the variants")
	}
	return nil
}

// refuseVariantMoveOverProductStock applies the same rule to a variant moved
// to another product by an update.
func (s *DefaultService) refuseVariantMoveOverProductStock(ctx context.Context, id string, data map[string]any) error {
	raw, present := data["product_id"]
	if !present || s.inventoryLookup == nil {
		return nil
	}
	next := strings.TrimSpace(conv.AsString(raw))
	stored, err := s.repo.Get(ctx, "ProductVariant", id)
	if err != nil {
		return err
	}
	if next == strings.TrimSpace(conv.AsString(stored["product_id"])) {
		return nil
	}
	return s.refuseVariantOverProductStock(ctx, next)
}
