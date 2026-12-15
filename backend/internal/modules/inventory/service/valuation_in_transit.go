package service

import (
	"context"
	"math"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// inTransitLine is stock shipped on a transfer not yet received: it left the
// source warehouse at the shipment's cost and is in no warehouse until it
// arrives, yet it is still the company's (the inventory account still holds
// it; no journal moves it on shipment).
type inTransitLine struct {
	productID, variantID string
	quantity             float64
	unitCost             float64
	hasCost              bool
}

// listInTransitStock reads the shipped (transfer_out) movements of the
// company's in-transit transfers, of one product when productID is set.
func listInTransitStock(ctx context.Context, repo plugincaps.CRUDPort, scope map[string]any, productID string) ([]inTransitLine, error) {
	transfers, err := listAllRows(ctx, repo, "StockTransfer", withFilter(scope, "status", stockTransferInTransit))
	if err != nil {
		return nil, err
	}
	ids := make([]any, 0, len(transfers))
	for _, t := range transfers {
		if id := conv.AsString(t["id"]); id != "" {
			ids = append(ids, id)
		}
	}
	var out []inTransitLine
	for start := 0; start < len(ids); start += valuationIDChunk {
		filters := withFilter(scope, "reference_id", map[string]any{"$in": ids[start:min(start+valuationIDChunk, len(ids))]})
		filters["reference_type"] = stockTransferReferenceType
		filters["movement_type"] = "transfer_out"
		if productID != "" {
			filters["product_id"] = productID
		}
		rows, err := listAllRows(ctx, repo, "StockMovement", filters)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			pid := conv.AsString(row["product_id"])
			qty, ok := conv.AsFloat64(row["quantity"])
			if pid == "" || !ok || math.IsNaN(qty) || math.IsInf(qty, 0) || qty >= 0 {
				continue
			}
			line := inTransitLine{productID: pid, variantID: conv.AsString(row["product_variant_id"]), quantity: -qty}
			if cost, present, err := storedAverageCost(row["unit_cost"]); err == nil && present {
				line.unitCost, line.hasCost = cost, true
			}
			out = append(out, line)
		}
	}
	return out, nil
}
