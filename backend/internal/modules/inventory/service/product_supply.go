package service

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// The stock of the parts per warehouse. What other documents hold is left out,
// as the till's own counts leave it out.
const partStockSQL = `SELECT l.warehouse_id, COALESCE(w.name, ''), l.product_id, COALESCE(l.product_variant_id, ''), SUM(l.quantity_on_hand)::float8
	FROM stock_levels l
	JOIN warehouses w ON w.id = l.warehouse_id AND w.is_active AND w.deleted_at IS NULL
	WHERE l.tenant_id = $1::uuid AND l.company_id = $2 AND l.product_id = ANY($3) AND ($4 = '' OR l.warehouse_id = $4)
		AND l.deleted_at IS NULL
	GROUP BY 1, 2, 3, 4`

// GetProductSupply says how many of a bundle can be sold, or of a product made
// ahead can be assembled, from the parts each warehouse has: as many as the
// part that runs out first allows. Two products made of the same part each
// count all of it.
func (s *DefaultService) GetProductSupply(ctx context.Context, req types.GetProductSupplyRequest) (*types.GetProductSupplyResponse, error) {
	if len(req.ProductIDs) == 0 || len(req.ProductIDs) > valuationIDChunk {
		return nil, apperr.Validation("product_ids must name between 1 and 500 products")
	}
	req.WarehouseID = strings.TrimSpace(req.WarehouseID)
	ctx, resolved, q, err := s.companyReader(ctx)
	if err != nil {
		return nil, err
	}
	lists, err := s.productParts(ctx, resolved.TenantID, resolved.CompanyID, req.ProductIDs)
	if err != nil {
		return nil, s.LogInfraError(ctx, "product_supply.parts", err)
	}
	out := &types.GetProductSupplyResponse{Items: []types.ProductSupply{}}
	if len(lists) == 0 {
		return out, nil
	}
	var parts []string
	for _, list := range lists {
		for _, part := range list.Parts {
			parts = append(parts, part.ProductID)
		}
	}
	rows, err := q.Query(ctx, partStockSQL, resolved.TenantID, resolved.CompanyID, parts, req.WarehouseID)
	if err != nil {
		return nil, s.LogInfraError(ctx, "product_supply.stock", err)
	}
	names := map[string]string{}
	if req.WarehouseID != "" {
		names[req.WarehouseID] = ""
	}
	stock := map[types.StockKey]float64{}
	var key types.StockKey
	var name string
	var onHand float64
	if _, err := pgx.ForEachRow(rows, []any{&key.WarehouseID, &name, &key.ProductID, &key.VariantID, &onHand}, func() error {
		names[key.WarehouseID] = name
		stock[key] += onHand
		return nil
	}); err != nil {
		return nil, s.LogInfraError(ctx, "product_supply.stock", err)
	}
	for product, list := range lists {
		for warehouseID, warehouseName := range names {
			item := supplyOf(list, func(part plugincaps.ProductPart) float64 {
				return stock[types.StockKey{ProductID: part.ProductID, VariantID: part.VariantID, WarehouseID: warehouseID}]
			})
			item.ProductID, item.VariantID = product.ProductID, product.VariantID
			item.WarehouseID, item.WarehouseName = warehouseID, warehouseName
			out.Items = append(out.Items, item)
		}
	}
	slices.SortFunc(out.Items, func(a, b types.ProductSupply) int {
		return cmp.Or(cmp.Compare(a.ProductID, b.ProductID), cmp.Compare(a.VariantID, b.VariantID),
			cmp.Compare(a.WarehouseName, b.WarehouseName), cmp.Compare(a.WarehouseID, b.WarehouseID))
	})
	return out, nil
}

func supplyOf(list plugincaps.ProductParts, onHand func(plugincaps.ProductPart) float64) types.ProductSupply {
	item := types.ProductSupply{Bundle: list.Bundle, UnitOfMeasure: list.Unit}
	if len(list.Parts) == 0 {
		item.Problem = "has no parts yet"
		return item
	}
	item.Available = math.Inf(1)
	for _, part := range list.Parts {
		if part.Unusable != "" {
			item.Available, item.Problem, item.LimitedBy = 0, part.Name+" "+part.Unusable, part.Name
			return item
		}
		// The epsilon keeps 0.3 of a part that takes 0.1 at three, not 2.9999.
		enough := math.Floor((math.Max(onHand(part), 0)/part.Quantity+trackingEpsilon)*1e4) / 1e4
		if enough < item.Available {
			item.Available, item.LimitedBy = enough, part.Name
		}
	}
	return item
}
