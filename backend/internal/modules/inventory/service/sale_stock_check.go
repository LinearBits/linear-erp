package service

import (
	"context"
	"slices"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CheckSaleStock judges each line by what the warehouse holds now, without
// locking it. Reservations are left out: a cart's own holds are released only
// as it is sold.
func (s *DefaultService) CheckSaleStock(ctx context.Context, req types.AtomicStockUpdateRequest) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.CheckSaleStock")
	defer span.End()

	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return err
	}
	if resolved.TenantID == "" || resolved.CompanyID == "" {
		return apperr.Forbidden("stock checks require company scope")
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)
	// A stock move names its document; this one is only asked about.
	req.Items = slices.Clone(req.Items)
	for i := range req.Items {
		req.Items[i].ReferenceID = "sale-stock-check"
	}
	cmds, err := stockMutationCommands(req)
	if err != nil {
		return err
	}
	if cmds, err = s.trackedStockCommands(ctx, cmds); err != nil {
		return err
	}
	left := make(map[types.StockKey]float64, len(cmds))
	for _, cmd := range cmds {
		key := types.StockKey{ProductID: cmd.ProductID, VariantID: cmd.VariantID, WarehouseID: cmd.WarehouseID}
		if _, seen := left[key]; !seen {
			level, err := s.stockLevel(ctx, resolved, key)
			if err != nil {
				return err
			}
			if level != nil {
				left[key] = level.QuantityOnHand
			}
		}
		left[key] += cmd.Delta
		if err := s.enforceNegativeStockPolicy(ctx, resolved, cmd, left[key], left[key]); err != nil {
			return err
		}
	}
	return nil
}
