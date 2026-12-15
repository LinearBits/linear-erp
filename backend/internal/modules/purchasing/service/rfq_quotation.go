package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// quotationLine is a supplier's price for one RFQ line.
type quotationLine struct {
	ProductID string  `json:"product_id"`
	VariantID string  `json:"product_variant_id,omitempty"`
	UnitPrice float64 `json:"unit_price"`
}

type quotationInputLine struct {
	ProductID string   `json:"product_id"`
	VariantID string   `json:"product_variant_id,omitempty"`
	UnitPrice *float64 `json:"unit_price"`
}

func (l quotationLine) key() rfqProductKey {
	return rfqProductKey{productID: l.ProductID, variantID: l.VariantID}
}

// priceQuotation checks the quotation prices every RFQ line once and sets
// its total from the RFQ quantities, in the RFQ currency's decimals.
func priceQuotation(rfq map[string]any, data map[string]any, decimals int) error {
	want, err := decodeLines[rfqLine](rfq["items"], "items")
	if err != nil {
		return err
	}
	got, err := decodeLines[quotationInputLine](data["items"], "items")
	if err != nil {
		return err
	}
	prices := make(map[rfqProductKey]quotationLine, len(got))
	for i := range got {
		input := got[i]
		if input.UnitPrice == nil || *input.UnitPrice < 0 || !validate.NumericFitsScale(*input.UnitPrice, 10, 4) {
			return apperr.Validation(fmt.Sprintf("quotation line %d needs a unit price of zero or more that fits numeric(14,4)", i+1))
		}
		l := quotationLine{ProductID: strings.TrimSpace(input.ProductID), VariantID: strings.TrimSpace(input.VariantID), UnitPrice: *input.UnitPrice}
		if _, dup := prices[l.key()]; dup {
			return apperr.Validation(fmt.Sprintf("quotation line %d prices a product twice", i+1))
		}
		prices[l.key()] = l
	}
	lines := make([]quotationLine, 0, len(want))
	var total float64
	for _, w := range want {
		if !rfqQuantityFitsOrder(w.Quantity) {
			return apperr.Validation("RFQ line quantity cannot fit a purchase order")
		}
		p, ok := prices[w.key()]
		if !ok {
			name := strings.TrimSpace(w.Description)
			if name == "" {
				name = w.ProductID
			}
			return apperr.Validation("the quotation has no price for " + name)
		}
		delete(prices, w.key())
		lines = append(lines, p)
		total += money.Round(w.Quantity*p.UnitPrice, decimals)
	}
	if len(prices) > 0 {
		return apperr.Validation("the quotation prices products the RFQ does not ask for")
	}
	total = money.Round(total, decimals)
	if !validate.NumericFitsScale(total, 10, 4) {
		return apperr.Validation("quotation total cannot fit a purchase order")
	}
	data["total_amount"] = total
	return storeLines(data, lines)
}

func normalizeQuotationLeadTime(data map[string]any) error {
	raw, present := data["lead_time_days"]
	if !present {
		return nil
	}
	days, ok := conv.AsFloat64(raw)
	if !ok || days < 0 || days != math.Trunc(days) || days > math.MaxInt32 {
		return apperr.Validation("lead_time_days must be a whole number of days, 0 or more")
	}
	data["lead_time_days"] = days
	return nil
}

func (h rfqHooks) normalizeQuotationCreate(ctx context.Context, data map[string]any) error {
	rfq, err := h.openRFQ(ctx, conv.AsString(data["rfq_id"]))
	if err != nil {
		return err
	}
	supplierID := strings.TrimSpace(conv.AsString(data["supplier_id"]))
	if supplierID == "" {
		return apperr.Validation("choose the supplier that quoted")
	}
	if err := requireInvitedRFQSupplier(rfq, supplierID); err != nil {
		return err
	}
	vendor, err := h.activeVendor(ctx, supplierID)
	if err != nil {
		return err
	}
	existing, _, err := h.port.List(ctx, types.EntityVendorQuotation, map[string]any{
		"rfq_id": rfq["id"], "supplier_id": supplierID,
	}, 1, 0)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return apperr.Conflict("this supplier already quoted on the RFQ; edit that quotation")
	}
	decimals, err := documentDecimals(ctx, h.port, rfq, "")
	if err != nil {
		return err
	}
	if err := priceQuotation(rfq, data, decimals); err != nil {
		return err
	}
	if err := normalizeQuotationLeadTime(data); err != nil {
		return err
	}
	data["supplier_id"] = supplierID
	data["supplier_name"] = vendor.Name
	data["currency"] = rfq["currency"]
	data["status"] = quotationReceived
	return nil
}

func (h rfqHooks) normalizeQuotationUpdate(ctx context.Context, id string, patch map[string]any) error {
	delete(patch, "total_amount")
	delete(patch, "currency")
	delete(patch, "supplier_name")
	current, err := h.port.Get(ctx, types.EntityVendorQuotation, id)
	if err != nil {
		return err
	}
	if current == nil {
		return apperr.NotFound("vendor_quotation", id)
	}
	if conv.AsString(current["status"]) != quotationReceived {
		return apperr.Validation("an " + conv.AsString(current["status"]) + " quotation cannot change")
	}
	for _, f := range []string{"rfq_id", "supplier_id", "status"} {
		if v, ok := patch[f]; ok && conv.AsString(v) != conv.AsString(current[f]) {
			return apperr.Validation(f + " of a quotation cannot change")
		}
	}
	rfq, err := h.openRFQ(ctx, conv.AsString(current["rfq_id"]))
	if err != nil {
		return err
	}
	if _, ok := patch["items"]; ok {
		decimals, err := documentDecimals(ctx, h.port, rfq, "")
		if err != nil {
			return err
		}
		if err := priceQuotation(rfq, patch, decimals); err != nil {
			return err
		}
	}
	return normalizeQuotationLeadTime(patch)
}

func (h rfqHooks) beforeQuotationDelete(ctx context.Context, id string) error {
	current, err := h.port.Get(ctx, types.EntityVendorQuotation, id)
	if err != nil || current == nil {
		return err
	}
	if _, err := h.openRFQ(ctx, conv.AsString(current["rfq_id"])); err != nil {
		return err
	}
	current, err = h.port.Get(ctx, types.EntityVendorQuotation, id)
	if err != nil || current == nil {
		return err
	}
	if conv.AsString(current["status"]) != quotationReceived {
		return apperr.Validation("an " + conv.AsString(current["status"]) + " quotation cannot be deleted")
	}
	return nil
}
