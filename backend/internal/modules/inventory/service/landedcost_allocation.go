package service

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// landedCostLine is one goods-receipt line with its allocation basis.
type landedCostLine struct {
	productID string
	variantID string
	quantity  float64
	unitCost  float64
	value     float64
	weight    float64
	volume    float64
}

func (l landedCostLine) basis(method string) float64 {
	switch method {
	case "by_weight":
		return l.weight
	case "by_volume":
		return l.volume
	case "by_quantity":
		return l.quantity
	default:
		return l.value
	}
}

var landedCostMethods = map[string]bool{"by_value": true, "by_weight": true, "by_volume": true, "by_quantity": true}

// landedCostReceiptPosted reports whether the receipt's goods are in stock:
// receiving writes a goods receipt as received when it posts it.
func landedCostReceiptPosted(gr map[string]any) bool {
	return strings.TrimSpace(conv.AsString(gr["status"])) == "received"
}

func sumLandedCostAmounts(costs []types.LandedCostLine, decimals int) (float64, error) {
	var total float64
	for _, c := range costs {
		if c.Amount <= 0 || !validate.NumericFitsScale(c.Amount, 10, decimals) {
			return 0, apperr.Validation("each cost amount must be positive and fit the company currency")
		}
		total += c.Amount
	}
	total = money.Round(total, decimals)
	if total <= 0 || !validate.NumericFitsScale(total, 10, 4) {
		return 0, apperr.Validation("total landed cost must be positive and fit numeric(14,4)")
	}
	return total, nil
}

func goodsReceiptLandedCostLines(gr map[string]any) ([]landedCostLine, error) {
	raw, err := decodeItemList(gr["items"])
	if err != nil {
		return nil, err
	}
	lines := make([]landedCostLine, 0, len(raw))
	for _, item := range raw {
		productID := crud.Stringify(item["product_id"])
		if productID == "" {
			continue
		}
		qty, err := receiptLineNumber(item, "quantity", true)
		if err != nil {
			return nil, err
		}
		unitCost, err := receiptLineNumber(item, "unit_cost", false)
		if err != nil {
			return nil, err
		}
		value, err := receiptLineNumber(item, "total", false)
		if err != nil {
			return nil, err
		}
		if value <= 0 {
			value = qty * unitCost
		}
		// What went back to the supplier carries no cost of getting here.
		returned, err := receiptLineNumber(item, "returned_quantity", false)
		if err != nil {
			return nil, err
		}
		if returned > 0 {
			kept := money.Round(qty-returned, money.MaxDecimals)
			if kept <= 0 {
				continue
			}
			value, qty = value*kept/qty, kept
		}
		weight, err := receiptLineNumber(item, "weight", false)
		if err != nil {
			return nil, err
		}
		volume, err := receiptLineNumber(item, "volume", false)
		if err != nil {
			return nil, err
		}
		lines = append(lines, landedCostLine{
			productID: productID,
			variantID: crud.Stringify(item["variant_id"]),
			quantity:  qty,
			unitCost:  unitCost,
			value:     value,
			weight:    weight,
			volume:    volume,
		})
	}
	return lines, nil
}

func receiptLineNumber(item map[string]any, field string, required bool) (float64, error) {
	raw := item[field]
	if raw == nil && !required {
		return 0, nil
	}
	value, ok := conv.AsFloat64(raw)
	if !ok || value < 0 || (required && value == 0) {
		constraint := "non-negative"
		if required {
			constraint = "positive"
		}
		return 0, apperr.Validation("goods receipt " + field + " must be a " + constraint + " finite number")
	}
	return value, nil
}

func decodeItemList(v any) ([]map[string]any, error) {
	switch t := v.(type) {
	case []map[string]any:
		for _, item := range t {
			if item == nil {
				return nil, apperr.Validation("goods receipt items must be objects")
			}
		}
		return t, nil
	case []any:
		out := make([]map[string]any, 0, len(t))
		for _, raw := range t {
			m, ok := raw.(map[string]any)
			if !ok || m == nil {
				return nil, apperr.Validation("goods receipt items must be objects")
			}
			out = append(out, m)
		}
		return out, nil
	case string:
		return decodeItemList(json.RawMessage(t))
	case []byte:
		return decodeItemList(json.RawMessage(t))
	case json.RawMessage:
		var out []map[string]any
		if err := json.Unmarshal(t, &out); err != nil {
			return nil, apperr.Validation("goods receipt items must be a list of objects")
		}
		return decodeItemList(out)
	case nil:
		return nil, nil
	}
	return nil, apperr.Validation("goods receipt items must be a list of objects")
}

type productLandedCost struct {
	productID string
	variantID string
	allocated float64
	quantity  float64
}

type productLandedCostKey struct {
	productID string
	variantID string
}

// allocateLandedCost splits totalCost over the lines by the chosen basis,
// assigning whole minor units by largest remainder before anything is persisted.
// Lines for the same product/variant are summed so each cost is updated once.
func allocateLandedCost(lines []landedCostLine, method string, totalCost float64, decimals int) ([]types.LandedCostAllocation, []productLandedCost, error) {
	if decimals < 0 || decimals > money.MaxDecimals || totalCost <= 0 || !validate.NumericFitsScale(totalCost, 10, decimals) {
		return nil, nil, apperr.Validation("total landed cost must fit the company currency")
	}
	weights := make([]float64, len(lines))
	var totalBasis float64
	for i, l := range lines {
		basis := l.basis(method)
		if math.IsNaN(basis) || math.IsInf(basis, 0) || basis < 0 {
			return nil, nil, apperr.Validation("goods receipt allocation basis must be a non-negative finite number")
		}
		weights[i] = basis
		totalBasis += basis
	}
	if totalBasis <= 0 || math.IsInf(totalBasis, 0) {
		return nil, nil, apperr.Validation(fmt.Sprintf("goods receipt lines have no %s to allocate landed costs by", strings.TrimPrefix(method, "by_")))
	}

	unitAmounts := money.Allocate(money.ToMinor(totalCost, decimals), weights)
	amounts := make([]float64, len(lines))
	for i, units := range unitAmounts {
		amounts[i] = money.FromMinor(units, decimals)
	}

	allocations := make([]types.LandedCostAllocation, 0, len(lines))
	var perProduct []productLandedCost
	index := map[productLandedCostKey]int{}
	for i, l := range lines {
		perUnit := 0.0
		if l.quantity > 0 {
			perUnit = math.Round(amounts[i]/l.quantity*10000) / 10000
		}
		ratio := 0.0
		if weights[i] > 0 {
			ratio = weights[i] / totalBasis
		}
		allocations = append(allocations, types.LandedCostAllocation{
			ProductID:         l.productID,
			VariantID:         l.variantID,
			OriginalCost:      l.unitCost,
			AllocatedCost:     amounts[i],
			PerUnitLandedCost: perUnit,
			AllocationRatio:   ratio,
		})
		key := productLandedCostKey{productID: l.productID, variantID: l.variantID}
		if j, ok := index[key]; ok {
			perProduct[j].allocated += amounts[i]
			perProduct[j].quantity += l.quantity
			continue
		}
		index[key] = len(perProduct)
		perProduct = append(perProduct, productLandedCost{productID: l.productID, variantID: l.variantID, allocated: amounts[i], quantity: l.quantity})
	}
	sort.Slice(perProduct, func(i, j int) bool {
		if perProduct[i].productID != perProduct[j].productID {
			return perProduct[i].productID < perProduct[j].productID
		}
		return perProduct[i].variantID < perProduct[j].variantID
	})
	return allocations, perProduct, nil
}
