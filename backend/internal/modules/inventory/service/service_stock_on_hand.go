package service

import (
	"context"
	"fmt"
	"sort"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// lockProductCostBasis serializes stock mutations and landed-cost updates for
// one product/variant across warehouses, so WAC reads a stable on-hand basis.
func lockProductCostBasis(ctx context.Context, tenantID, productID, variantID string) error {
	tx := db.TxFromContext(ctx)
	if tx == nil || tenantID == "" || productID == "" {
		return nil
	}
	key := tenantID + ":" + productID + ":" + variantID
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('wac:' || $1::text, 0))", key); err != nil {
		return fmt.Errorf("lock product cost basis: %w", err)
	}
	return nil
}

func lockProductValuationBasis(ctx context.Context, tenantID, productID string, exclusive bool) error {
	tx := db.TxFromContext(ctx)
	if tx == nil || tenantID == "" || productID == "" {
		return nil
	}
	query := "SELECT pg_advisory_xact_lock_shared(hashtextextended('stock-product:' || $1::text, 0))"
	if exclusive {
		query = "SELECT pg_advisory_xact_lock(hashtextextended('stock-product:' || $1::text, 0))"
	}
	if _, err := tx.Exec(ctx, query, tenantID+":"+productID); err != nil {
		return fmt.Errorf("lock product valuation basis: %w", err)
	}
	return nil
}

func lockStockProductValuations(ctx context.Context, tenantID string, cmds []stockMutationCommand, exclusive bool) error {
	seen := make(map[string]bool, len(cmds))
	products := make([]string, 0, len(cmds))
	for _, cmd := range cmds {
		if !seen[cmd.ProductID] {
			seen[cmd.ProductID] = true
			products = append(products, cmd.ProductID)
		}
	}
	sort.Strings(products)
	for _, productID := range products {
		if err := lockProductValuationBasis(ctx, tenantID, productID, exclusive); err != nil {
			return err
		}
	}
	return nil
}

func lockStockCostBases(ctx context.Context, tenantID string, cmds []stockMutationCommand) error {
	type costKey struct{ productID, variantID string }
	seen := make(map[costKey]bool, len(cmds))
	keys := make([]costKey, 0, len(cmds))
	for _, cmd := range cmds {
		key := costKey{cmd.ProductID, cmd.VariantID}
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].productID != keys[j].productID {
			return keys[i].productID < keys[j].productID
		}
		return keys[i].variantID < keys[j].variantID
	})
	for _, key := range keys {
		if err := lockProductCostBasis(ctx, tenantID, key.productID, key.variantID); err != nil {
			return err
		}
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
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return 0, err
	}
	if resolved.TenantID == "" || resolved.CompanyID == "" {
		return 0, apperr.Forbidden("stock totals require company scope")
	}
	if productID == "" {
		return 0, apperr.Validation("product_id is required")
	}
	filters := map[string]any{
		"product_id": productID,
		"tenant_id":  resolved.TenantID,
		"company_id": resolved.CompanyID,
	}
	if variantID != "" {
		filters["product_variant_id"] = variantID
	}
	total, err := s.Repo().Sum(ctx, "StockLevel", column, filters)
	if err != nil {
		return 0, logging.LogInfraErrorAndReturn(
			ctx, "inventory.stock_quantity.sum_levels_failed", "inventory.service", "sum_levels", err,
		)
	}
	return total, nil
}
