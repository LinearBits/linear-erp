package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/itemcode"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// addImportItemCode puts a row's classification code in the payload. A row
// that names only the list has none to say it of.
func addImportItemCode(payload map[string]any, item types.ProductImportItem) {
	if strings.TrimSpace(item.ItemCode) == "" {
		return
	}
	payload[itemcode.FieldCode] = item.ItemCode
	if strings.TrimSpace(item.ItemCodeList) != "" {
		payload[itemcode.FieldList] = item.ItemCodeList
	}
}

// checkImportFields refuses a row that gives a field the caller's role may not
// write. What the import fills in itself is not held against anybody, nor is
// the name a row must carry when the product has it already.
func (s *DefaultService) checkImportFields(ctx context.Context, item types.ProductImportItem, create bool, storedName string) string {
	given := buildProductImportPayload(item, "", "", false)
	delete(given, "company_id")
	if !create && given["name"] == storedName {
		delete(given, "name")
	}
	if strings.TrimSpace(item.CategoryID) != "" || strings.TrimSpace(item.CategoryName) != "" {
		given["category_id"] = true
	}
	action := plugincaps.ActionEdit
	if create {
		action = plugincaps.ActionCreate
	}
	if err := s.requireWritable(ctx, "Product", given, action); err != nil {
		return apperr.ClientMessage(err)
	}
	return ""
}

func buildProductImportPayload(item types.ProductImportItem, companyID, categoryID string, isCreate bool) map[string]any {
	payload := map[string]any{
		"company_id": companyID,
		"name":       strings.TrimSpace(item.Name),
	}
	if sku := strings.TrimSpace(item.SKU); sku != "" {
		payload["sku"] = sku
	}
	if barcode := strings.TrimSpace(item.Barcode); barcode != "" {
		payload["barcode"] = barcode
	}
	if desc := strings.TrimSpace(item.Description); desc != "" {
		payload["description"] = desc
	}
	if categoryID != "" {
		payload["category_id"] = categoryID
	}
	if item.Price != nil {
		payload["price"] = *item.Price
	} else if isCreate {
		payload["price"] = 0.0
	}
	if item.CostPrice != nil {
		payload["cost_price"] = *item.CostPrice
	}
	if uom := strings.TrimSpace(item.UnitOfMeasure); uom != "" {
		payload["unit_of_measure"] = uom
	}
	if pt := strings.TrimSpace(item.ProductType); pt != "" {
		payload["product_type"] = strings.ToLower(pt)
	}
	if item.TrackInventory != nil {
		payload["track_inventory"] = *item.TrackInventory
	} else if isCreate {
		pt := strings.ToLower(strings.TrimSpace(item.ProductType))
		payload["track_inventory"] = !stocklessProductTypes[pt]
	}
	if item.AvailableInPOS != nil {
		payload["available_in_pos"] = *item.AvailableInPOS
	} else if isCreate {
		payload["available_in_pos"] = true
	}
	if item.ReorderLevel != nil {
		payload["reorder_level"] = *item.ReorderLevel
	}
	addImportBuying(payload, item)
	addImportItemCode(payload, item)
	if category := strings.TrimSpace(item.TaxCategory); category != "" {
		payload["tax_category"] = category
	}
	if item.TaxRate != nil {
		payload["tax_rate"] = *item.TaxRate
	}
	if len(item.CustomFields) > 0 {
		payload[customfields.Column] = item.CustomFields
	}
	if img := strings.TrimSpace(item.ImageURL); img != "" {
		payload["image_url"] = img
	}
	if item.IsActive != nil {
		payload["is_active"] = *item.IsActive
	} else if isCreate {
		payload["is_active"] = true
	}
	return payload
}
