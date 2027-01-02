package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func listPurchaseOrderItems(ctx context.Context, port plugincaps.CRUDPort, poID string) ([]map[string]any, error) {
	const pageSize int32 = 200
	var out []map[string]any
	for offset := int32(0); ; offset += pageSize {
		page, err := port.ListData(ctx, "PurchaseOrderItem", map[string]any{"purchase_order_id": poID}, pageSize, offset)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if int32(len(page)) < pageSize {
			return out, nil
		}
	}
}

// purchaseOrderLineFrozenFields cannot change on a line of an approved order.
var purchaseOrderLineFrozenFields = []string{"purchase_order_id", "product_id", "product_variant_id", "quantity", "unit_price", "discount_amount", "line_total", "tax_amount",
	packs.FieldQuantity, packs.FieldSize, packs.FieldPrice}

// normalizeLine validates a line's quantity, price and discount (compared in
// the order currency's minor units).
func normalizeLine(line map[string]any, decimals int) error {
	if strings.TrimSpace(conv.AsString(line["product_id"])) == "" {
		return apperr.Validation("each purchase order line needs a product")
	}
	qty, qtyOK := conv.AsFloat64(line["quantity"])
	price, priceOK := 0.0, true
	if line["unit_price"] != nil {
		price, priceOK = conv.AsFloat64(line["unit_price"])
	}
	discount, discountOK := 0.0, true
	if line["discount_amount"] != nil {
		discount, discountOK = conv.AsFloat64(line["discount_amount"])
	}
	switch {
	case !qtyOK || qty <= 0:
		return apperr.Validation("purchase order line quantity must be greater than zero")
	case !priceOK:
		return apperr.Validation("purchase order line unit price must be a finite number")
	case price < 0:
		return apperr.Validation("purchase order line unit price cannot be negative")
	case !discountOK:
		return apperr.Validation("purchase order line discount must be a finite number")
	case math.IsInf(packs.Gross(line), 0):
		return apperr.Validation("purchase order line amount exceeds the supported range")
	case !validate.NumericFitsScale(qty, 10, 4):
		return apperr.Validation("purchase order line quantity supports at most four decimal places and must fit the supported range")
	case !validate.NumericFitsScale(price, 10, 4):
		return apperr.Validation("purchase order line unit price supports at most four decimal places and must fit the supported range")
	case !validate.NumericFitsScale(discount, 10, 4):
		return apperr.Validation("purchase order line discount supports at most four decimal places and must fit the supported range")
	case !validate.NumericFitsScale(purchaseOrderLineNet(line, decimals), 10, 4):
		return apperr.Validation("purchase order line total exceeds the supported range")
	case discount < 0 || money.ToMinor(discount, decimals) > money.ToMinor(packs.Gross(line), decimals):
		return apperr.Validation("purchase order line discount must be between zero and the line amount")
	}
	return nil
}

func validatePurchaseOrderLines(items []map[string]any, decimals int) error {
	for _, item := range items {
		if err := normalizeLine(item, decimals); err != nil {
			return err
		}
	}
	return nil
}

// requireOrderableProducts refuses lines whose product is missing, archived,
// inactive or not purchasable: receiving could never post their stock. A line
// without a description is named after its product, so receipts and bills
// read the product, not its id.
func requireOrderableProducts(ctx context.Context, port plugincaps.CRUDPort, items []map[string]any) error {
	names := map[string]string{}
	validatedKeys := map[rfqProductKey]bool{}
	for _, item := range items {
		id := strings.TrimSpace(conv.AsString(item["product_id"]))
		if id == "" {
			continue
		}
		name, seen := names[id]
		if !seen {
			var err error
			if name, err = orderableProductName(ctx, port, id); err != nil {
				return err
			}
			names[id] = name
		}
		key := rfqProductKey{productID: id, variantID: strings.TrimSpace(conv.AsString(item["product_variant_id"]))}
		if !validatedKeys[key] {
			if err := requireOrderableVariant(ctx, port, key, name); err != nil {
				return err
			}
			validatedKeys[key] = true
		}
		if strings.TrimSpace(conv.AsString(item["description"])) == "" && name != "" {
			item["description"] = name
		}
	}
	return nil
}

func requireOrderableVariant(ctx context.Context, port plugincaps.CRUDPort, key rfqProductKey, productName string) error {
	if key.variantID == "" {
		variants, err := port.ListData(ctx, "ProductVariant", map[string]any{"product_id": key.productID, "is_active": true, "__skip_total": true}, 1, 0)
		if err != nil {
			return err
		}
		if len(variants) > 0 {
			return apperr.Validation("choose the variant of " + firstProductLabel(productName, key.productID))
		}
		return nil
	}
	variant, err := port.Get(ctx, "ProductVariant", key.variantID)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if variant == nil || conv.AsString(variant["product_id"]) != key.productID ||
		conv.ToBool(variant["archived"]) || conv.ToBool(variant["voided"]) || variant["deleted_at"] != nil ||
		(variant["is_active"] != nil && !conv.ToBool(variant["is_active"])) {
		return apperr.Validation("choose an active variant of " + firstProductLabel(productName, key.productID))
	}
	return nil
}

func firstProductLabel(name, id string) string {
	if name != "" {
		return name
	}
	return "product " + id
}

func orderableProductName(ctx context.Context, port plugincaps.CRUDPort, id string) (string, error) {
	product, err := port.Get(ctx, "Product", id)
	if err != nil && !apperr.IsNotFound(err) {
		return "", err
	}
	if product == nil {
		return "", apperr.Validation("product " + id + " was not found")
	}
	stored := strings.TrimSpace(conv.AsString(product["name"]))
	name := firstProductLabel(stored, id)
	switch {
	case conv.ToBool(product["archived"]) || conv.ToBool(product["voided"]) || product["deleted_at"] != nil:
		return "", apperr.Validation(name + " is archived and cannot be ordered")
	case product["is_active"] != nil && !conv.ToBool(product["is_active"]):
		return "", apperr.Validation(name + " is inactive and cannot be ordered")
	case product["is_purchasable"] != nil && !conv.ToBool(product["is_purchasable"]):
		return "", apperr.Validation(name + " is not purchasable")
	case product["track_inventory"] != nil && !conv.ToBool(product["track_inventory"]):
		// Receiving only takes goods into stock: the order could never be
		// received or closed out. A service is billed directly.
		return "", apperr.Validation(name + " keeps no stock, so it cannot be received on a purchase order; record the supplier's bill for it instead")
	}
	return stored, nil
}

func (h purchaseOrderHooks) normalizeLineCreate(ctx context.Context, data map[string]any) error {
	po, err := h.parent(ctx, conv.AsString(data["purchase_order_id"]))
	if err != nil {
		return err
	}
	if purchaseOrderLocked(conv.AsString(po["status"])) {
		return apperr.Validation("lines cannot be added to a purchase order once it is submitted; have it rejected to rework it")
	}
	if data[packs.FieldQuantity] != nil && data[packs.FieldPrice] == nil && conv.ToFloat64(data["unit_price"]) != 0 {
		return apperr.Validation("a line ordered in packs needs the price of a pack").WithDetails(map[string]any{"field": packs.FieldPrice})
	}
	sent := conv.ToFloat64(data["quantity"])
	pack, err := h.packLine(ctx, data)
	if err != nil {
		return err
	}
	if pack.Used() {
		if err := pack.CheckUnits(sent); err != nil {
			return err
		}
	}
	if err := h.applySupplierPrice(ctx, po, data, pack); err != nil {
		return err
	}
	if pack.Used() {
		if err := pricePackLine(data, pack); err != nil {
			return err
		}
	}
	decimals, err := documentDecimals(ctx, h.port, po, "")
	if err != nil {
		return err
	}
	if err := normalizeLine(data, decimals); err != nil {
		return err
	}
	if err := requireOrderableProducts(ctx, h.port, []map[string]any{data}); err != nil {
		return err
	}
	data["line_total"] = purchaseOrderLineNet(data, decimals)
	data["received_quantity"] = 0.0
	return nil
}

func (h purchaseOrderHooks) normalizeLineUpdate(ctx context.Context, id string, patch map[string]any) error {
	current, err := h.port.Get(ctx, "PurchaseOrderItem", id)
	if err != nil {
		return err
	}
	if current == nil {
		return apperr.NotFound("purchase_order_item", id)
	}
	poID := conv.AsString(current["purchase_order_id"])
	po, err := h.parent(ctx, poID)
	if err != nil {
		return err
	}
	current, err = h.port.Get(ctx, "PurchaseOrderItem", id)
	if err != nil {
		return err
	}
	if current == nil {
		return apperr.NotFound("purchase_order_item", id)
	}
	if conv.AsString(current["purchase_order_id"]) != poID {
		return apperr.Conflict("purchase order line changed while updating")
	}
	if received, supplied := patch["received_quantity"]; supplied {
		stored := current["received_quantity"]
		if stored == nil {
			stored = 0.0
		}
		if !sameValue(received, stored) {
			return apperr.Validation("received_quantity can only change through receiving")
		}
		delete(patch, "received_quantity")
	}
	if purchaseOrderLocked(conv.AsString(po["status"])) {
		if f, changed := firstChangedField(patch, current, purchaseOrderLineFrozenFields); changed {
			return apperr.Validation(f + " of a submitted or approved purchase order line cannot be changed")
		}
		if _, changed := firstChangedField(patch, current, []string{packs.FieldUnit}); changed && current[packs.FieldQuantity] != nil {
			return apperr.Validation("the pack of a submitted or approved purchase order line cannot be changed")
		}
		return nil
	}
	if v, ok := patch["purchase_order_id"]; ok && !sameValue(v, current["purchase_order_id"]) {
		return apperr.Validation("a purchase order line cannot move to another order")
	}
	merged := make(map[string]any, len(current)+len(patch))
	for k, v := range current {
		merged[k] = v
	}
	for k, v := range patch {
		merged[k] = v
	}
	if err := h.repackLine(ctx, current, patch, merged); err != nil {
		return err
	}
	decimals, err := documentDecimals(ctx, h.port, po, "")
	if err != nil {
		return err
	}
	if err := normalizeLine(merged, decimals); err != nil {
		return err
	}
	if _, changed := firstChangedField(patch, current, []string{"product_id", "product_variant_id"}); changed {
		if desc, sent := patch["description"]; !sent || strings.TrimSpace(conv.AsString(desc)) == "" {
			merged["description"] = ""
		}
		if err := requireOrderableProducts(ctx, h.port, []map[string]any{merged}); err != nil {
			return err
		}
		patch["description"] = merged["description"]
	}
	patch["line_total"] = purchaseOrderLineNet(merged, decimals)
	return nil
}

func (h purchaseOrderHooks) beforeLineDelete(ctx context.Context, id string) error {
	current, err := h.port.Get(ctx, "PurchaseOrderItem", id)
	if err != nil || current == nil {
		return err
	}
	poID := conv.AsString(current["purchase_order_id"])
	po, err := h.parent(ctx, poID)
	if err != nil {
		return err
	}
	if purchaseOrderLocked(conv.AsString(po["status"])) {
		return apperr.Validation("lines cannot be removed from a purchase order once it is submitted; have it rejected to rework it")
	}
	items, err := listPurchaseOrderItems(ctx, h.port, poID)
	if err != nil {
		return err
	}
	remaining := items[:0]
	for _, it := range items {
		if conv.AsString(it["id"]) != id {
			remaining = append(remaining, it)
		}
	}
	if len(remaining) == 0 {
		return apperr.Validation("a purchase order needs at least one line; delete the draft order instead of its last line")
	}
	return h.writeTotals(ctx, po, remaining)
}

func (h purchaseOrderHooks) afterLineCreate(ctx context.Context, data map[string]any) error {
	if ctx.Value(deferOrderTotalsKey{}) == conv.AsString(data["purchase_order_id"]) {
		return nil
	}
	return h.refreshTotals(ctx, conv.AsString(data["purchase_order_id"]))
}

func (h purchaseOrderHooks) afterLineUpdate(ctx context.Context, id string, _ map[string]any) error {
	current, err := h.port.Get(ctx, "PurchaseOrderItem", id)
	if err != nil || current == nil {
		return err
	}
	if ctx.Value(deferOrderTotalsKey{}) == conv.AsString(current["purchase_order_id"]) {
		return nil
	}
	return h.refreshTotals(ctx, conv.AsString(current["purchase_order_id"]))
}
