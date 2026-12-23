package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// SalesDeliveryParts lists what the bundles on a delivery's lines are made of
// (plugincaps.SalesOrderStockPort), for the pick list: the parts are on the
// shelves, the bundle is not.
func (s *DefaultService) SalesDeliveryParts(ctx context.Context, delivery map[string]any) ([]plugincaps.SalesDeliveryPart, error) {
	deliveryID, scope, err := deliveryScope(ctx, delivery)
	if err != nil {
		return nil, err
	}
	items, err := decodeInvoiceItems(delivery["items"])
	if err != nil {
		return nil, err
	}
	lines := make([]invoiceStockLine, len(items))
	ids := make([]string, 0, len(items))
	for i, item := range items {
		product, variant := itemRefs(item)
		lines[i] = invoiceStockLine{ProductID: product.ID, VariantID: variant.ID, Quantity: conv.ToFloat64(item["quantity"])}
		if product.ID != "" {
			ids = append(ids, product.ID)
		}
	}
	made, err := s.productParts(ctx, scope.TenantID, scope.CompanyID, ids)
	if err != nil {
		return nil, err
	}
	var sent shippedBundles
	if err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if sent, err = bundlesShippedBy(txCtx, scope, invoiceStockDocDelivery, deliveryID); err != nil || len(sent) > 0 {
			return err
		}
		sent, err = s.setAsideBundles(txCtx, scope, conv.AsString(delivery["sales_order_id"]))
		return err
	}); err != nil {
		return nil, err
	}
	out := []plugincaps.SalesDeliveryPart{}
	var stocked []stockItem
	for i, line := range lines {
		if line.ProductID == "" || line.Quantity <= 0 {
			continue
		}
		recipes, err := recipesOf(line, sent, made, true)
		if err != nil {
			return nil, err
		}
		first := len(out)
		for _, recipe := range recipes {
			for _, part := range recipe.Parts {
				quantity := money.Round(part.Quantity*recipe.Quantity, money.MaxDecimals)
				at := first
				for at < len(out) && (out[at].ProductID != part.ProductID || out[at].VariantID != part.VariantID) {
					at++
				}
				if at == len(out) {
					out = append(out, plugincaps.SalesDeliveryPart{Line: i, ProductID: part.ProductID, VariantID: part.VariantID})
					stocked = append(stocked, stockItem{productID: part.ProductID, variantID: part.VariantID})
				}
				out[at].Quantity = money.Round(out[at].Quantity+quantity, money.MaxDecimals)
			}
		}
	}
	if len(out) == 0 {
		return out, nil
	}
	rows, err := s.stockItemRows(ctx, stocked)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Name, out[i].SKU = productLabel(rows.product(out[i].ProductID), rows.variant(out[i].VariantID))
		if strings.TrimSpace(out[i].Name) == "" {
			out[i].Name = "A deleted product"
		}
	}
	return out, nil
}
