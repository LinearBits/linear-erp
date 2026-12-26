package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The serials a line would ship, oldest first (sellableSerialsSQL), locked for
// the caller's transaction. A serial another transaction is selling is passed
// over, so two documents made at once never choose the same unit.
const pickSerialsSQL = `SELECT serial
	FROM serial_numbers
	WHERE tenant_id = $1::uuid AND company_id = $2 AND product_id = $3 AND status = 'available' AND deleted_at IS NULL
		AND (product_variant_id IS NULL OR product_variant_id = NULLIF($4, ''))
		AND (warehouse_id IS NULL OR warehouse_id = $5)
	ORDER BY created_at, serial
	LIMIT $6
	FOR UPDATE SKIP LOCKED`

// PickUnits chooses the warehouse and the units a document line ships when
// nobody chose them (plugincaps.UnitPickPort): the serial numbers longest in
// stock, or the batches that expire first. What the caller named is kept. A
// product that keeps no stock, or is not tracked, ships as a quantity: nothing
// is chosen for it. It moves nothing; the document's stock issue checks the
// units again.
func (s *DefaultService) PickUnits(ctx context.Context, req plugincaps.UnitPickRequest) (plugincaps.UnitPick, error) {
	out := req.Named
	out.WarehouseID = strings.TrimSpace(out.WarehouseID)
	productID, variantID := strings.TrimSpace(req.ProductID), strings.TrimSpace(req.VariantID)
	if productID == "" {
		return out, nil
	}
	if req.Quantity <= 0 || math.IsNaN(req.Quantity) || math.IsInf(req.Quantity, 0) {
		return out, apperr.Validation("the quantity to ship must be more than zero")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return out, err
	}
	product, err := s.Repo().Get(ctx, "Product", productID)
	if apperr.IsNotFound(err) || (err == nil && product == nil) {
		// The document refuses a product it cannot find.
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("load the product to ship: %w", err)
	}
	if !catalogrow.ProductTracksStock(product) {
		return out, nil
	}
	tracking, err := s.trackingOf(ctx, productID, variantID)
	if err != nil {
		return out, err
	}
	if !tracking.serial && !tracking.batch {
		return out, nil
	}
	if out.WarehouseID == "" {
		if out.WarehouseID, err = s.invoiceDefaultWarehouse(ctx, resolved); err != nil {
			return out, err
		}
	}
	if out.WarehouseID != "" && s.auth != nil {
		wh, whErr := s.Repo().Get(ctx, "Warehouse", out.WarehouseID)
		if whErr != nil {
			return out, whErr
		}
		if wh == nil || strings.TrimSpace(fmt.Sprint(wh["company_id"])) != resolved.CompanyID {
			return out, apperr.NotFound("Warehouse", out.WarehouseID)
		}
		if allowed, limited := plugincaps.StrictBranchLimit(ctx, s.auth, "warehouse", plugincaps.ActionView); limited {
			ok := false
			for _, id := range allowed {
				if id == out.WarehouseID {
					ok = true
					break
				}
			}
			if !ok {
				return out, apperr.Forbidden("this warehouse is outside your scope")
			}
		}
		if !s.auth.PassesDataScope(ctx, "warehouse", wh) {
			return out, apperr.Forbidden("this warehouse is outside your scope")
		}
	}
	if tracking.serial && len(out.SerialNumbers) == 0 {
		units := math.Round(req.Quantity)
		if math.Abs(req.Quantity-units) > trackingEpsilon {
			return out, apperr.Validation(tracking.name + " is tracked by serial number: it is sold in whole units")
		}
		if out.SerialNumbers, err = pickSerials(ctx, resolved, tracking.name, productID, variantID, out.WarehouseID, int(units)); err != nil {
			return out, err
		}
	}
	if tracking.batch && len(out.Batches) == 0 {
		if tracking.serial {
			// Which batch a serial belongs to is the user's knowledge.
			return out, apperr.Validation(tracking.name + " is tracked by serial number and by batch: say which batches its units are from")
		}
		picked, err := s.PickBatches(ctx, []types.StockUpdateItem{{
			ProductID: productID, VariantID: variantID, WarehouseID: out.WarehouseID, QuantityChange: -req.Quantity,
		}})
		if err != nil {
			return out, err
		}
		out.Batches = picked[0]
	}
	return out, nil
}

func pickSerials(ctx context.Context, resolved tenant.ResolvedScope, name, productID, variantID, warehouseID string, units int) ([]string, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil, apperr.Internal("choosing serial numbers requires a transaction", nil)
	}
	rows, err := tx.Query(ctx, pickSerialsSQL, resolved.TenantID, resolved.CompanyID, productID, variantID, warehouseID, units)
	if err != nil {
		return nil, fmt.Errorf("choose serial numbers: %w", err)
	}
	serials, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("choose serial numbers: %w", err)
	}
	if len(serials) < units {
		return nil, apperr.InsufficientStock(fmt.Sprintf("Not enough %s with a serial number in stock: %d needed, %d there.", name, units, len(serials)))
	}
	return serials, nil
}
