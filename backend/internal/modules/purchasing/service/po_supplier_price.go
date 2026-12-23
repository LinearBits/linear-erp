package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// applySupplierPrice fills a new line from the supplier's price list, for the
// order's currency and day: the unit price when the line has none, and the
// supplier's code for the item. A line in packs is priced by the pack. A
// price that was sent, zero included, stays.
func (h purchaseOrderHooks) applySupplierPrice(ctx context.Context, po, line map[string]any, pack packs.Packs) error {
	supplierID, productID := conv.AsString(po["supplier_id"]), strings.TrimSpace(conv.AsString(line["product_id"]))
	quantity, ok := conv.AsFloat64(line["quantity"])
	priceField := "unit_price"
	if pack.Used() {
		priceField = packs.FieldPrice
	}
	priced, coded := line[priceField] != nil, strings.TrimSpace(conv.AsString(line["supplier_sku"])) != ""
	if supplierID == "" || productID == "" || !ok || (priced && coded) {
		return nil
	}
	vendors, err := h.vendors.Resolve(ctx)
	if err != nil {
		return err
	}
	companyID := conv.AsString(po["company_id"])
	currency := strings.TrimSpace(conv.AsString(po["currency"]))
	if currency == "" {
		if currency, err = plugincaps.CompanyCurrency(ctx, h.port, companyID); err != nil {
			return err
		}
	}
	prices, err := vendors.SupplierPrices(ctx, []plugincaps.SupplierPriceQuery{{
		VendorID: supplierID, ProductID: productID, VariantID: strings.TrimSpace(conv.AsString(line["product_variant_id"])),
		Quantity: quantity, Unit: pack.Unit, Currency: currency, Day: h.orderDay(ctx, po, companyID),
	}})
	if err != nil {
		return err
	}
	if len(prices) == 0 || prices[0] == nil {
		return nil
	}
	switch {
	case priced:
	case pack.Used():
		line[priceField] = prices[0].PriceOf(pack.Size)
	default:
		line[priceField] = prices[0].UnitPrice
	}
	if !coded && prices[0].SupplierSKU != "" {
		line["supplier_sku"] = prices[0].SupplierSKU
	}
	return nil
}

func (h purchaseOrderHooks) orderDay(ctx context.Context, po map[string]any, companyID string) string {
	if issued := conv.ToTime(po["issued_at"]); !issued.IsZero() {
		return issued.Format(time.DateOnly)
	}
	return companyday.TodayString(ctx, h.port, companyID, time.Now())
}
