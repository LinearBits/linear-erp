package service

import (
	"cmp"
	"math"
	"slices"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// reorderProduct is what the plan needs of a product or variant.
type reorderProduct struct {
	supplierID      string
	cost            float64
	reorderQuantity float64
	maxStock        float64
	leadTimeDays    int
}

// quantityToOrder is how much brings an item back over its reorder level: what
// the company's own reorder rule suggests, else its reorder quantity (at least
// what brings it back to the level), else up to its maximum, else to twice the
// level; less what is on its way. Whole units, rounded up.
func quantityToOrder(onHand, threshold, onOrder, suggested, reorderQuantity, maxStock float64) float64 {
	var need float64
	switch {
	case suggested > 0:
		need = suggested
	case reorderQuantity > 0:
		need = max(reorderQuantity, threshold-onHand)
	case maxStock > threshold:
		need = maxStock - onHand
	default:
		need = max(threshold*2-onHand, 1)
	}
	return max(0, math.Ceil(money.Round(need-onOrder, money.MaxDecimals)))
}

// spareStock is what a warehouse holds, free to move, over what it wants
// itself: its maximum, else twice its reorder level. A warehouse without a
// level of its own keeps to the item's.
func spareStock(w plugincaps.ReorderWarehouse, itemThreshold float64) float64 {
	level := w.Threshold
	if level <= 0 {
		level = itemThreshold
	}
	keep := level * 2
	if w.Threshold > 0 && w.MaxStock > level {
		keep = w.MaxStock
	}
	return max(0, math.Floor(money.Round(w.Available-keep, money.MaxDecimals)))
}

// planReorder works out what to move and what to buy. A warehouse that is low
// by its own level is filled from the ones that can spare it, the fullest
// first, and the rest is bought for it. What the company as a whole is short
// of is bought on top. onOrder is what open purchase orders still bring, per
// warehouse; an order for no warehouse counts once, for the first that is low.
func planReorder(items []plugincaps.ReorderItem, products map[plannedItem]reorderProduct, onOrder map[types.OpenOrderKey]float64) types.ReorderPlan {
	plan := types.ReorderPlan{Transfers: []types.TransferSuggestion{}, Purchases: []types.PurchaseSuggestion{}}
	coming := map[plannedItem]float64{}
	for key, quantity := range onOrder {
		coming[plannedItem{key.ProductID, key.VariantID}] += quantity
	}
	for _, item := range items {
		key := plannedItem{item.ProductID, item.VariantID}
		product := products[key]
		purchase := types.PurchaseSuggestion{
			ProductID: item.ProductID, VariantID: item.VariantID, Name: item.Name, VariantName: item.VariantName, SKU: item.SKU,
			SupplierID: product.supplierID, UnitCost: product.cost, LeadTimeDays: product.leadTimeDays,
		}
		anywhere := onOrder[types.OpenOrderKey{ProductID: item.ProductID, VariantID: item.VariantID}]
		spare := map[string]float64{}
		for _, w := range item.Warehouses {
			if !w.Low() {
				spare[w.WarehouseID] = spareStock(w, item.Threshold)
			}
		}
		bought := 0.0
		for _, w := range item.Warehouses {
			if !w.Low() {
				continue
			}
			reorderQuantity := product.reorderQuantity
			if w.MaxStock > w.Threshold {
				reorderQuantity = 0
			}
			expected := w.Incoming + onOrder[types.OpenOrderKey{ProductID: item.ProductID, VariantID: item.VariantID, WarehouseID: w.WarehouseID}]
			taken := min(anywhere, quantityToOrder(w.OnHand, w.Threshold, expected, w.SuggestedQuantity, reorderQuantity, w.MaxStock))
			anywhere, expected = anywhere-taken, expected+taken
			need := quantityToOrder(w.OnHand, w.Threshold, expected, w.SuggestedQuantity, reorderQuantity, w.MaxStock)
			moved := false
			for _, from := range fullestFirst(spare) {
				if need <= 0 {
					break
				}
				quantity := min(need, spare[from])
				plan.Transfers = append(plan.Transfers, types.TransferSuggestion{
					FromWarehouseID: from, ToWarehouseID: w.WarehouseID,
					ProductID: item.ProductID, VariantID: item.VariantID, Name: item.Name, VariantName: item.VariantName, SKU: item.SKU,
					OnHand: w.OnHand, Threshold: w.Threshold, Spare: spare[from], Quantity: quantity,
				})
				spare[from], need, moved = spare[from]-quantity, need-quantity, true
			}
			if need <= 0 && (moved || expected <= 0) {
				continue
			}
			forWarehouse := purchase
			forWarehouse.WarehouseID, forWarehouse.OnHand, forWarehouse.Threshold = w.WarehouseID, w.OnHand, w.Threshold
			forWarehouse.OnOrder, forWarehouse.Quantity, forWarehouse.Priority = expected, need, w.Priority
			bought += need
			plan.Purchases = append(plan.Purchases, forWarehouse)
		}
		if !item.Low() {
			continue
		}
		purchase.OnHand, purchase.Threshold, purchase.OnOrder, purchase.Priority = item.OnHand, item.Threshold, coming[key], item.Priority
		purchase.Quantity = quantityToOrder(item.OnHand, item.Threshold, coming[key]+bought, item.SuggestedQuantity, product.reorderQuantity, product.maxStock)
		if purchase.Quantity > 0 || bought == 0 {
			plan.Purchases = append(plan.Purchases, purchase)
		}
	}
	return plan
}

// plannedItem is a variant, or a product without variants.
type plannedItem struct{ productID, variantID string }

// fullestFirst are the warehouses with something to spare, most first.
func fullestFirst(spare map[string]float64) []string {
	var out []string
	for id, quantity := range spare {
		if quantity > 0 {
			out = append(out, id)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(spare[b], spare[a]), cmp.Compare(a, b))
	})
	return out
}

// inWholePacks rounds a suggestion up to whole packs of the supplier's, at the
// listed price.
func inWholePacks(s types.PurchaseSuggestion, price plugincaps.SupplierPrice) types.PurchaseSuggestion {
	s.UnitCost, s.Listed, s.CostHidden = price.UnitPrice, true, false
	if price.LeadTimeDays > 0 {
		s.LeadTimeDays = price.LeadTimeDays
	}
	s.Unit, s.UnitsPerPack, s.PackPrice, s.PackQuantity = "", 0, 0, 0
	if price.UnitsPerPack > 0 {
		s.Unit, s.UnitsPerPack, s.PackPrice = price.Unit, price.UnitsPerPack, price.PackPrice
		s.PackQuantity = math.Ceil(money.Round(s.Quantity/price.UnitsPerPack, money.MaxDecimals))
		s.Quantity = money.Round(s.PackQuantity*price.UnitsPerPack, money.MaxDecimals)
	}
	return s
}
