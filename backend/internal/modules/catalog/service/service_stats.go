package service

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) GetProductQuickStats(ctx context.Context, productID string) (*types.ProductQuickStats, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetProductQuickStats")
	defer span.End()
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}

	// The product must be visible in the caller's scope; a foreign or deleted
	// id is not found, not a row of zeros.
	product, err := s.products.GetTyped(ctx, productID)
	if err != nil {
		return nil, err
	}
	stats := &types.ProductQuickStats{
		Unit:     strings.TrimSpace(product.UnitOfMeasure),
		MinStock: product.MinStockLevel,
		MaxStock: product.MaxStockLevel,
	}

	inBranches := func(filters map[string]any) map[string]any { return filters }
	if branches, limited := plugincaps.BranchLimit(ctx, s.authz, "stocklevel", plugincaps.ActionView); limited {
		stats.BranchesOnly = true
		if len(branches) == 0 {
			return stats, nil
		}
		inBranches = func(filters map[string]any) map[string]any {
			filters["warehouse_id"] = map[string]any{"$in": branches}
			return filters
		}
	}

	// Stock from inventory.lookup: every level of the product (one per
	// warehouse and variant).
	items, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, err := s.inventoryLookup.ListStockLevels(ctx, inBranches(map[string]any{"product_id": productID}), limit, offset)
		return page, err
	})
	if err != nil {
		return nil, err
	}
	var levels []struct {
		QuantityOnHand   float64 `json:"quantity_on_hand"`
		QuantityReserved float64 `json:"quantity_reserved"`
	}
	if convErr := conv.ToStruct(items, &levels); convErr != nil {
		return nil, convErr
	}
	for _, l := range levels {
		stats.TotalStock += l.QuantityOnHand
		stats.TotalReserved += l.QuantityReserved
	}
	stats.ForecastedQty = stats.TotalStock - stats.TotalReserved

	// A count that fails is an error, not a zero: "0 sold" about a product that
	// sells every day is worse than no answer.
	if stats.SerialCount, err = s.repo.Count(ctx, "SerialNumber", inBranches(map[string]any{"product_id": productID})); err != nil {
		return nil, err
	}

	// A movement's quantity is signed: stock in is positive (receipts,
	// returns, transfers in), stock out negative (sales, transfers out).
	inMoves, err := s.repo.Count(ctx, "StockMovement", inBranches(map[string]any{"product_id": productID, "quantity": map[string]any{"$gt": 0}}))
	if err != nil {
		return nil, err
	}
	stats.InCount = int(inMoves)

	outMoves, err := s.repo.Count(ctx, "StockMovement", inBranches(map[string]any{"product_id": productID, "quantity": map[string]any{"$lt": 0}}))
	if err != nil {
		return nil, err
	}
	stats.OutCount = int(outMoves)

	if stats.BranchesOnly {
		return stats, nil
	}

	// Sold is what left on sales that count, less what came back: a voided
	// sale sold nothing and a returned unit is not sold.
	statsCompanyID := cmp.Or(resolved.CompanyID, product.CompanyID)
	qty, sales, err := s.salesLookup.ProductSoldQuantity(ctx, resolved.TenantID, statsCompanyID, productID)
	if err != nil && !errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, err
	}
	stats.SoldQty, stats.SoldOrderCount = qty, int(sales)
	if n, ok := s.distinctPurchaseOrderCount(ctx, productID, resolved.TenantID, statsCompanyID); ok {
		stats.PurchaseOrders = n
	}

	return stats, nil
}

func (s *DefaultService) distinctPurchaseOrderCount(
	ctx context.Context,
	productID, tenantID, companyID string,
) (int64, bool) {
	result, err := s.repo.QueryEntityPage(ctx, "PurchaseOrderItem", plugincaps.QueryPageParams{
		Filters: map[string]any{
			"product_id":        productID,
			"tenant_id":         tenantID,
			"company_id":        companyID,
			"purchase_order_id": map[string]any{"$ne": ""},
		},
		GroupBy: "purchase_order_id", GroupBuckets: true, IncludeTotalGroups: true, Limit: 1,
	})
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "catalog.product_stats.po_count_failed",
			logging.ErrorAttr(err),
			slog.String("product_id", productID),
		)
		return 0, false
	}
	if result.TotalGroups == nil {
		return 0, false
	}
	return *result.TotalGroups, true
}
