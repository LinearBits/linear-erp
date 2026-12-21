package service

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	lockCostBasisSQL            = "SELECT pg_advisory_xact_lock(hashtextextended('wac:' || $1::text, 0))"
	lockValuationBasisSQL       = "SELECT pg_advisory_xact_lock(hashtextextended('stock-product:' || $1::text, 0))"
	lockValuationBasisSharedSQL = "SELECT pg_advisory_xact_lock_shared(hashtextextended('stock-product:' || $1::text, 0))"
)

// lockProductCostBasis serializes stock mutations and landed-cost updates for
// one product/variant across warehouses, so WAC reads a stable on-hand basis.
func lockProductCostBasis(ctx context.Context, tenantID, productID, variantID string) error {
	return lockStockCostBases(ctx, tenantID, []stockMutationCommand{{ProductID: productID, VariantID: variantID}})
}

func lockProductValuationBasis(ctx context.Context, tenantID, productID string, exclusive bool) error {
	return lockStockProductValuations(ctx, tenantID, []stockMutationCommand{{ProductID: productID}}, exclusive)
}

// lockStockProductValuations takes the valuation lock of every product the
// commands move, in product order.
func lockStockProductValuations(ctx context.Context, tenantID string, cmds []stockMutationCommand, exclusive bool) error {
	tx := db.TxFromContext(ctx)
	if tx == nil || tenantID == "" {
		return nil
	}
	products := make(map[string]struct{}, len(cmds))
	for _, cmd := range cmds {
		if cmd.ProductID != "" {
			products[cmd.ProductID] = struct{}{}
		}
	}
	query := lockValuationBasisSharedSQL
	if exclusive {
		query = lockValuationBasisSQL
	}
	batch := &pgx.Batch{}
	for _, productID := range slices.Sorted(maps.Keys(products)) {
		batch.Queue(query, tenantID+":"+productID)
	}
	if err := db.ExecBatch(ctx, tx, batch); err != nil {
		return fmt.Errorf("lock product valuation basis: %w", err)
	}
	return nil
}

// lockStockCostBases takes the cost lock of every item the commands move, in
// product and variant order.
func lockStockCostBases(ctx context.Context, tenantID string, cmds []stockMutationCommand) error {
	tx := db.TxFromContext(ctx)
	if tx == nil || tenantID == "" {
		return nil
	}
	items := make(map[stockItem]struct{}, len(cmds))
	for _, cmd := range cmds {
		if cmd.ProductID != "" {
			items[cmd.item()] = struct{}{}
		}
	}
	batch := &pgx.Batch{}
	for _, item := range slices.SortedFunc(maps.Keys(items), func(a, b stockItem) int {
		return cmp.Or(cmp.Compare(a.productID, b.productID), cmp.Compare(a.variantID, b.variantID))
	}) {
		batch.Queue(lockCostBasisSQL, tenantID+":"+item.productID+":"+item.variantID)
	}
	if err := db.ExecBatch(ctx, tx, batch); err != nil {
		return fmt.Errorf("lock product cost basis: %w", err)
	}
	return nil
}

// totalOnHand is the product's on-hand stock over every warehouse (and every
// variant), or the variant's when variantID is set. Callers must hold
// lockProductCostBasis for this SKU inside the same transaction.
func (s *DefaultService) totalOnHand(ctx context.Context, productID, variantID string) (float64, error) {
	return s.sumStockQuantity(ctx, productID, variantID, "quantity_on_hand")
}

func (s *DefaultService) AvailableStockQuantity(ctx context.Context, productID string) (float64, error) {
	return s.sumStockQuantity(ctx, productID, "", "quantity_available")
}

func (s *DefaultService) sumStockQuantity(ctx context.Context, productID, variantID, column string) (float64, error) {
	read, err := stockQuantityRead(ctx, productID, variantID, column)
	if err != nil {
		return 0, err
	}
	total, err := s.Repo().Sum(ctx, read.Entity, read.Sum, read.Filters)
	if err != nil {
		return 0, logging.LogInfraErrorAndReturn(
			ctx, "inventory.stock_quantity.sum_levels_failed", "inventory.service", "sum_levels", err,
		)
	}
	return total, nil
}

func stockQuantityRead(ctx context.Context, productID, variantID, column string) (plugincaps.EntityRead, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return plugincaps.EntityRead{}, err
	}
	if resolved.TenantID == "" || resolved.CompanyID == "" {
		return plugincaps.EntityRead{}, apperr.Forbidden("stock totals require company scope")
	}
	if productID == "" {
		return plugincaps.EntityRead{}, apperr.Validation("product_id is required")
	}
	filters := map[string]any{
		"product_id": productID,
		"tenant_id":  resolved.TenantID,
		"company_id": resolved.CompanyID,
	}
	if variantID != "" {
		filters["product_variant_id"] = variantID
	}
	return plugincaps.EntityRead{Entity: "StockLevel", Sum: column, Filters: filters}, nil
}
