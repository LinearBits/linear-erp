package service

import (
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// allocateReturnItems takes each requested quantity from the sale's open lines
// (after prior returns) and prices it at what the customer actually paid for
// the line and its own tax, rounded cumulatively per line (net and gross; the
// tax is their difference). The restocking fee
// is taken off the pre-tax value, and tax is refunded on what is left. Amounts
// round to the sale currency's decimals.
func allocateReturnItems(
	items []plugincaps.ReturnItemItem,
	openLines []returnOpenLine,
	restockingFeePct float64,
	decimals int,
) ([]plugincaps.ValidatedReturnItem, []string) {
	needsExplicitVariantByProduct := productIDsRequiringExplicitVariant(openLines)
	working := cloneReturnOpenLines(openLines)
	validated := make([]plugincaps.ValidatedReturnItem, 0, len(items))
	var issues []string
	for i, item := range items {
		productID := strings.TrimSpace(item.ProductID)
		returnQty := item.Quantity
		variantID := strings.TrimSpace(item.VariantID)
		if productID == "" {
			issues = append(issues, fmt.Sprintf("items[%d] missing product_id", i))
			continue
		}
		if !validReturnQuantity(returnQty) {
			issues = append(issues, fmt.Sprintf("product %s: quantity must be finite and > 0", productID))
			continue
		}
		if variantID == "" {
			if _, ambiguous := needsExplicitVariantByProduct[productID]; ambiguous {
				issues = append(issues, fmt.Sprintf(
					"product %s: product_variant_id (or variant_id) is required because this sale has multiple variant lines for this product",
					productID,
				))
				continue
			}
		}

		need := returnQty
		var net, tax float64
		matchedVariant := variantID
		for j := range working {
			if need <= 0 {
				break
			}
			if !lineMatchesReturnRequest(working[j], productID, variantID) ||
				working[j].Remaining <= 0 {
				continue
			}
			take := math.Min(need, working[j].Remaining)
			// The units' gross (what the customer paid for them) is rounded
			// once and the tax is what is left of it after the net. Rounding
			// net and tax each on their own gave one of two 180.00 shirts
			// 157.90 + 22.11 = 180.01 back.
			netShare := working[j].share(working[j].Net, take, decimals)
			net += netShare
			tax += working[j].share(working[j].Net+working[j].Tax, take, decimals) - netShare
			working[j].Remaining -= take
			need -= take
			if matchedVariant == "" {
				matchedVariant = working[j].VariantID
			}
		}
		if need > returnQuantityEpsilon || returnQty-need <= 0 {
			issues = append(issues, fmt.Sprintf(
				"product %s: return qty %.4f exceeds remaining quantity for this product/variant (after prior returns and lines already allocated in this request)",
				productID, returnQty,
			))
			continue
		}
		returnQty -= need

		keep := 1 - restockingFeePct/100
		lineRefund := money.Round(net, decimals)
		fee := money.Round(net*restockingFeePct/100, decimals)
		sub := money.Round(lineRefund-fee, decimals)
		lineTax := money.Round(tax*keep, decimals)
		unitPrice := math.Round(net/returnQty*1e4) / 1e4
		if _, ok := money.ToMinorChecked(unitPrice, money.MaxDecimals); !ok {
			issues = append(issues, fmt.Sprintf("product %s: unit price exceeds the supported range", productID))
			continue
		}
		validated = append(validated, plugincaps.ValidatedReturnItem{
			RequestIndex:  i,
			ProductID:     productID,
			VariantID:     matchedVariant,
			Quantity:      returnQty,
			UnitPrice:     unitPrice,
			LineRefund:    lineRefund,
			RestockingFee: fee,
			Subtotal:      sub,
			Tax:           lineTax,
			NetRefund:     money.Round(sub+lineTax, decimals),
		})
	}
	return validated, issues
}

// estimateReturnPreTaxValue sums expected line refunds for policy evaluation.
func estimateReturnPreTaxValue(items []plugincaps.ReturnItemItem, openLines []returnOpenLine, decimals int) float64 {
	if len(items) == 0 || len(openLines) == 0 {
		return 0
	}
	working := cloneReturnOpenLines(openLines)
	var total float64
	for _, item := range items {
		if item.ProductID == "" || !validReturnQuantity(item.Quantity) {
			continue
		}
		need := item.Quantity
		for i := range working {
			if need <= returnQuantityEpsilon {
				break
			}
			if !lineMatchesReturnRequest(working[i], item.ProductID, item.VariantID) ||
				working[i].Remaining <= returnQuantityEpsilon {
				continue
			}
			take := math.Min(need, working[i].Remaining)
			total += working[i].share(working[i].Net, take, decimals)
			working[i].Remaining -= take
			need -= take
		}
	}
	return money.Round(total, decimals)
}
