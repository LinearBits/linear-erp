package service

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/productfields"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"

	"go.opentelemetry.io/otel/codes"
)

func (s *DefaultService) GetStockLevel(
	ctx context.Context,
	key types.StockKey,
) (_ *types.StockLevelResponse, err error) {
	ctx, span := observability.StartSpan(ctx, "inventory.GetStockLevel")
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()
	ctx = s.ContextWithOp(ctx, "GetStockLevel")
	ctx = withProductThresholdCache(ctx)

	// Scope the lookup to the caller's tenant/company so on-hand/available/reserved
	// quantities of other companies cannot be read by guessing product+warehouse.
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}

	level, err := s.stockLevel(ctx, resolved, key)
	if err != nil {
		return nil, s.LogInfraError(ctx, "stock_level.get", err)
	}
	if level == nil {
		level = &types.StockLevel{ProductID: key.ProductID, VariantID: key.VariantID, WarehouseID: key.WarehouseID}
	}

	reorder, safety := s.productReorderThresholds(ctx, key.ProductID)
	return &types.StockLevelResponse{
		ProductID:         level.ProductID,
		VariantID:         level.VariantID,
		WarehouseID:       level.WarehouseID,
		QuantityOnHand:    level.QuantityOnHand,
		QuantityAvailable: level.QuantityAvailable,
		QuantityReserved:  level.QuantityReserved,
		UOM:               level.UOM,
		ReorderPoint:      reorder,
		SafetyStock:       safety,
	}, nil
}

// stockLevel reads the stock row of key, nil when there is none.
func (s *DefaultService) stockLevel(ctx context.Context, resolved tenant.ResolvedScope, key types.StockKey) (*types.StockLevel, error) {
	levels, _, err := s.stockLevels.ListTyped(ctx, stockLevelFilters(resolved.TenantID, resolved.CompanyID, key), 1, 0)
	if err != nil {
		return nil, err
	}
	if len(levels) == 0 {
		return nil, nil
	}
	if levels[0].Key() != key {
		return nil, fmt.Errorf("read stock level: wrong product, variant, or warehouse")
	}
	return &levels[0], nil
}

// productReorderThresholds returns reorder/safety thresholds from the product row when available;
// a product without its own reorder level takes the company's low-stock level.
// BE-012: uses a request-scoped cache map (via context) so bulk GetStockLevel loops avoid N+1
// catalog lookups. Call withProductThresholdCache(ctx) at bulk entry points; single reads still
// benefit when GetStockLevel is invoked twice for the same product in one request.
func (s *DefaultService) productReorderThresholds(ctx context.Context, productID string) (reorder, safety float64) {
	if productID == "" {
		return 0, 0
	}
	if cache := productThresholdCacheFrom(ctx); cache != nil {
		if hit, ok := cache[productID]; ok {
			return hit.reorder, hit.safety
		}
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "inventory.reorder_thresholds.scope_failed",
			logging.ErrorAttr(err),
			slog.String("product_id", productID),
		)
		return 0, 0
	}
	rows, _, err := s.catalogLookup.ListProductRecords(ctx, map[string]any{
		"id":         productID,
		"tenant_id":  resolved.TenantID,
		"company_id": resolved.CompanyID,
	}, 1, 0)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "inventory.reorder_thresholds.product_lookup_failed",
			logging.ErrorAttr(err),
			slog.String("product_id", productID),
		)
		return 0, 0
	}
	if len(rows) == 0 {
		return 0, 0
	}
	reorder, safety = productfields.ReorderPoint(rows[0]), conv.ToFloat64(rows[0]["safety_stock"])
	if reorder <= 0 {
		reorder = s.companyLowStockLevel(ctx, resolved.TenantID, resolved.CompanyID)
	}
	if cache := productThresholdCacheFrom(ctx); cache != nil {
		cache[productID] = productThresholds{reorder: reorder, safety: safety}
	}
	return reorder, safety
}

// ProductReorderPoint implements Service. Wrap a loop over many products in
// WithProductThresholdCache so each product is read once.
func (s *DefaultService) ProductReorderPoint(ctx context.Context, productID string) float64 {
	reorder, _ := s.productReorderThresholds(ctx, productID)
	return reorder
}

// WithProductThresholdCache caches product thresholds for the rest of a request.
func WithProductThresholdCache(ctx context.Context) context.Context {
	return withProductThresholdCache(ctx)
}

type productThresholds struct {
	reorder, safety float64
}

type productThresholdCacheKey struct{}

func withProductThresholdCache(ctx context.Context) context.Context {
	if productThresholdCacheFrom(ctx) != nil {
		return ctx
	}
	return context.WithValue(ctx, productThresholdCacheKey{}, map[string]productThresholds{})
}

func productThresholdCacheFrom(ctx context.Context) map[string]productThresholds {
	cache, _ := ctx.Value(productThresholdCacheKey{}).(map[string]productThresholds)
	return cache
}

// assertWarehouseOwnership verifies the warehouse identified by warehouseID
// exists and belongs to the resolved tenant/company before any stock mutation
// is applied. This prevents a caller from moving or reconciling stock against a
// warehouse owned by a different company. The DB-level company filter is
// defense-in-depth; this is the explicit application-level guard.
func (s *DefaultService) assertWarehouseOwnership(
	ctx context.Context,
	tenantID, companyID, warehouseID string,
) error {
	_, err := s.ownedWarehouseName(ctx, tenantID, companyID, warehouseID)
	return err
}

// ownedWarehouseName is the name of the company's warehouse, refusing one
// that is not the company's.
func (s *DefaultService) ownedWarehouseName(ctx context.Context, tenantID, companyID, warehouseID string) (string, error) {
	warehouses, err := s.deps.CRUD.ListData(ctx, "Warehouse", map[string]any{
		"id":         warehouseID,
		"tenant_id":  tenantID,
		"company_id": companyID,
		"__fields":   []string{"id", "name", "is_active", "archived"},
	}, 1, 0)
	if err != nil {
		return "", s.LogInfraError(ctx, "warehouse.ownership_check", err)
	}
	if len(warehouses) == 0 {
		return "", apperr.Forbidden("warehouse does not belong to the current company")
	}
	// Nothing moves through a warehouse taken out of use (it is refused
	// while it holds stock, so nothing is stranded there).
	name := conv.AsString(warehouses[0]["name"])
	if active, ok := warehouses[0]["is_active"].(bool); (ok && !active) || warehouses[0]["archived"] == true {
		return "", apperr.Validation("warehouse " + name + " is inactive or archived; activate it before moving stock through it")
	}
	return name, nil
}
