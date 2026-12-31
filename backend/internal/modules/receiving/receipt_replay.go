package receiving

import (
	"context"
	"math"
	"strings"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Legacy quick receipts and order receipts reconstruct the total from the posted lines.
func (r *receiver) replayReceipt(
	ctx context.Context,
	scope receiptScope,
	head receiptHead,
	lines []receiptLine,
	postedTotal *float64,
) (float64, string, error) {
	var total float64
	switch {
	case postedTotal == nil:
		decimals, err := r.currencyDecimals(ctx, scope, head.Currency)
		if err != nil {
			return 0, "", err
		}
		total, err = receiptDocumentTotal(lines, decimals)
		if err != nil {
			return 0, "", err
		}
	case *postedTotal < 0 || math.IsNaN(*postedTotal) || math.IsInf(*postedTotal, 0):
		return 0, "", apperr.Conflict("posted receipt has an invalid total")
	default:
		total = *postedTotal
	}
	billID, err := r.receipts.PostedReceiptBillID(ctx, scope, head.ID)
	return total, billID, err
}

func matchesPurchaseOrderReceipt(request receivingtypes.ReceivePurchaseOrderRequest, stored []receiptLine) bool {
	return receiptLinesMatch(len(request.Lines), stored, func(i int, line receiptLine) bool {
		requested := request.Lines[i]
		lineID := strings.TrimSpace(requested.PurchaseOrderLineID)
		productID := strings.TrimSpace(requested.ProductID)
		variantID := strings.TrimSpace(requested.VariantID)
		if lineID == "" && productID == "" {
			return false
		}
		return line.WarehouseID == request.WarehouseID &&
			validStockQuantity(line.Quantity) && validStockQuantity(requested.Quantity) &&
			money.Round(line.Quantity, money.MaxDecimals) == money.Round(requested.Quantity, money.MaxDecimals) &&
			(lineID == "" || lineID == line.PurchaseOrderLineID) &&
			(productID == "" || productID == line.ProductID) &&
			(variantID == "" || variantID == line.VariantID) &&
			sameReceiptTracking(requested.Tracking, line.Tracking)
	})
}

func matchesQuickReceipt(requested, stored []receiptLine) bool {
	return receiptLinesMatch(len(requested), stored, func(i int, previous receiptLine) bool {
		line := requested[i]
		if line.ProductID != previous.ProductID || line.VariantID != previous.VariantID ||
			line.WarehouseID != previous.WarehouseID || !validStockQuantity(previous.Quantity) ||
			line.Quantity != money.Round(previous.Quantity, money.MaxDecimals) {
			return false
		}
		if line.PackCost == nil && previous.PackCost == nil {
			if !validate.NumericFitsScale(previous.UnitCost, 10, 4) ||
				line.UnitCost != money.Round(previous.UnitCost, money.MaxDecimals) {
				return false
			}
		} else if !samePacks(line, previous) {
			return false
		}
		return sameReceiptTracking(line.Tracking, previous.Tracking)
	})
}

func receiptLinesMatch(count int, stored []receiptLine, matches func(int, receiptLine) bool) bool {
	if count != len(stored) {
		return false
	}
	ordered := true
	for i, line := range stored {
		if !matches(i, line) {
			ordered = false
			break
		}
	}
	if ordered {
		return true
	}
	candidates := make([][]int, count)
	for i := 0; i < count; i++ {
		for j, line := range stored {
			if matches(i, line) {
				candidates[i] = append(candidates[i], j)
			}
		}
		if len(candidates[i]) == 0 {
			return false
		}
	}
	owners := make([]int, count)
	for i := range owners {
		owners[i] = -1
	}
	// A product-only match may need to move when a later line names a specific order line.
	var assign func(int, []bool) bool
	assign = func(request int, visited []bool) bool {
		for _, storedIndex := range candidates[request] {
			if visited[storedIndex] {
				continue
			}
			visited[storedIndex] = true
			if owners[storedIndex] == -1 || assign(owners[storedIndex], visited) {
				owners[storedIndex] = request
				return true
			}
		}
		return false
	}
	for i := 0; i < count; i++ {
		assigned := false
		for _, storedIndex := range candidates[i] {
			if owners[storedIndex] == -1 {
				owners[storedIndex] = i
				assigned = true
				break
			}
		}
		if assigned {
			continue
		}
		if !assign(i, make([]bool, count)) {
			return false
		}
	}
	return true
}

func sameReceiptTracking(a, b receivingtypes.Tracking) bool {
	if strings.TrimSpace(a.BatchNumber) != b.BatchNumber || strings.TrimSpace(a.ExpiryDate) != b.ExpiryDate || len(a.SerialNumbers) != len(b.SerialNumbers) {
		return false
	}
	serials := make(map[string]int, len(b.SerialNumbers))
	for _, serial := range b.SerialNumbers {
		serials[serial]++
	}
	for _, serial := range a.SerialNumbers {
		normalized := strings.TrimSpace(serial)
		if serials[normalized] == 0 {
			return false
		}
		serials[normalized]--
	}
	return true
}
