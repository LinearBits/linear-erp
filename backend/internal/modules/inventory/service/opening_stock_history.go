package service

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A warehouse may open several lots of a SKU before normal stock activity.
// Each lot is opened once. The final check runs under the stock mutation locks.
func (s *DefaultService) checkOpeningStockHistory(ctx context.Context, scope tenant.ResolvedScope, product, variant, warehouse, batch string) error {
	filters := map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"product_id": product, "warehouse_id": warehouse,
		"__fields": []string{"movement_type", "reference_type", "reference_id"},
	}
	if variant != "" {
		filters["product_variant_id"] = variant
	}
	pageSize := int32(1)
	if batch != "" {
		pageSize = valuationIDChunk
	}
	for offset := int32(0); ; offset += pageSize {
		moves, err := s.Repo().ListData(ctx, "StockMovement", maps.Clone(filters), pageSize, offset)
		if err != nil {
			return fmt.Errorf("check opening stock movements: %w", err)
		}
		if len(moves) == 0 {
			return nil
		}
		if batch == "" {
			return apperr.Validation("opening stock can only be entered before the product has any stock movement in this warehouse; receive goods with a goods receipt or post an adjustment instead")
		}
		if err := s.checkPreviousOpeningLots(ctx, scope, warehouse, batch, moves); err != nil {
			return err
		}
		if len(moves) < int(pageSize) {
			return nil
		}
	}
}

func (s *DefaultService) checkPreviousOpeningLots(ctx context.Context, scope tenant.ResolvedScope, warehouse, batch string, moves []map[string]any) error {
	closed := apperr.Validation("opening lots can only be entered before other stock activity for this product in this warehouse")
	ids := make([]string, 0, len(moves))
	for _, move := range moves {
		if conv.AsString(move["movement_type"]) != "adjustment" || conv.AsString(move["reference_type"]) != "stock_adjustment" {
			return closed
		}
		ids = append(ids, conv.AsString(move["reference_id"]))
	}
	adjustments, err := s.Repo().ListData(ctx, "StockAdjustment", map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "warehouse_id": warehouse,
		"adjustment_type": openingStockAdjustmentType, "status": stockAdjustmentPosted,
		"id": map[string]any{"$in": ids}, "__full_row": true,
	}, int32(len(ids)), 0)
	if err != nil {
		return fmt.Errorf("check prior opening lots: %w", err)
	}
	if len(adjustments) != len(moves) {
		return closed
	}
	for _, adjustment := range adjustments {
		raw, _ := adjustment["raw_payload"].(map[string]any)
		prior := strings.TrimSpace(conv.AsString(raw["batch_number"]))
		if prior == "" {
			return closed
		}
		if prior == batch {
			return apperr.Validation("opening stock has already been entered for this batch in this warehouse")
		}
	}
	return nil
}
