package plugincaps

import (
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// StockQuantityFitsScale checks the range and four decimal places of numeric(19,4) stock columns.
func StockQuantityFitsScale(q float64) bool {
	return validate.NumericFitsScale(q, 15, 4)
}

// ReceiptStockOptions configures stock item construction from receipt lines.
type ReceiptStockOptions struct {
	ReferenceID string
	// ReferenceNumber is the receipt's number, stored on its stock movements.
	ReferenceNumber    string
	MovementType       string
	DefaultWarehouseID string
}

// BuildReceiptStockItems validates receipt lines and maps them to stock mutations.
func BuildReceiptStockItems(lines []PurchaseReceiveLine, opts ReceiptStockOptions) ([]StockItem, error) {
	if len(lines) == 0 {
		return nil, apperr.Validation("at least one receipt line is required")
	}
	opts.ReferenceID = strings.TrimSpace(opts.ReferenceID)
	opts.MovementType = strings.TrimSpace(opts.MovementType)
	opts.DefaultWarehouseID = strings.TrimSpace(opts.DefaultWarehouseID)
	if opts.ReferenceID == "" {
		return nil, apperr.Validation("reference_id is required")
	}
	if opts.MovementType == "" {
		return nil, apperr.Validation("movement_type is required")
	}

	items := make([]StockItem, 0, len(lines))
	for _, line := range lines {
		line.ProductID = strings.TrimSpace(line.ProductID)
		line.VariantID = strings.TrimSpace(line.VariantID)
		line.WarehouseID = strings.TrimSpace(line.WarehouseID)
		if line.ProductID == "" || !(line.Quantity > 0) || !StockQuantityFitsScale(line.Quantity) {
			return nil, apperr.Validation("each line requires product_id and positive quantity with at most four decimal places")
		}
		if !(line.UnitCost >= 0) || math.IsInf(line.UnitCost, 0) {
			return nil, apperr.Validation("each line requires a finite non-negative unit_cost")
		}
		if math.IsInf(line.Quantity*line.UnitCost, 0) {
			return nil, apperr.Validation("receipt line value exceeds the supported range")
		}
		warehouseID := line.WarehouseID
		if warehouseID == "" {
			warehouseID = opts.DefaultWarehouseID
		}
		if warehouseID == "" {
			return nil, apperr.Validation("each line requires a warehouse_id")
		}
		items = append(items, StockItem{
			ProductID:       line.ProductID,
			VariantID:       line.VariantID,
			WarehouseID:     warehouseID,
			Delta:           line.Quantity,
			MovementType:    opts.MovementType,
			ReferenceID:     opts.ReferenceID,
			ReferenceNumber: opts.ReferenceNumber,
			UnitCost:        line.UnitCost,
			SerialNumbers:   line.SerialNumbers,
			Batches:         line.Batches,
		})
	}
	return items, nil
}

// GoodsReceiptJournalKey is the dedupe key of the journal a goods receipt
// posts (Dr inventory / Cr goods received not invoiced); a bill for the
// receipt looks it up to clear what it accrued.
func GoodsReceiptJournalKey(receiptID string) string {
	return "goods-receipt:" + receiptID
}

// GoodsReturnJournalKey is the dedupe key of the journal a return to the
// supplier posts (Dr goods received not invoiced / Cr inventory).
func GoodsReturnJournalKey(returnID string) string {
	return "goods-return:" + returnID
}
