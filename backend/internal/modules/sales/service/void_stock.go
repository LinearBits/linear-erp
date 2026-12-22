package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func (s *DefaultService) restoreVoidStock(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	existing map[string]any,
	tenantID, companyID, saleID, reason string,
	now time.Time,
) error {
	if strings.TrimSpace(companyID) == "" {
		return apperr.Forbidden("stock restore requires company scope")
	}
	if err := s.restoreVoidSerials(ctx, repo, existing, tenantID, companyID, saleID, now); err != nil {
		return err
	}
	// A void puts back exactly what the sale's stock movements took out, into
	// the warehouse it left from and at the cost it left at (what the void's
	// journal reverses from inventory). Lines that moved no stock (services,
	// gift cards) have no movement and put nothing back.
	movements, err := listSaleStockMovements(ctx, repo, tenantID, companyID, saleID)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "sales.void.stock_movements_failed", "sales.service", "void_restore", err)
	}
	batches := voidedBatches(existing["items"], movements)
	items := make([]plugincaps.StockItem, 0, len(movements))
	for _, m := range movements {
		qty := -conv.ToFloat64(m["quantity"])
		if qty <= 0 {
			continue
		}
		items = append(items, plugincaps.StockItem{
			ProductID:       crud.Stringify(m["product_id"]),
			VariantID:       crud.Stringify(m["product_variant_id"]),
			WarehouseID:     crud.Stringify(m["warehouse_id"]),
			Delta:           qty,
			MovementType:    "void_reversal",
			ReferenceID:     saleID,
			ReferenceNumber: crud.Stringify(existing["sale_number"]),
			UnitCost:        math.Abs(conv.ToFloat64(m["unit_cost"])),
			// The cost the sale recorded, zero included, is what comes back.
			UnitCostProvided: m["unit_cost"] != nil,
			SerialNumbers:    movementSerials(m["serial_number"]),
			Batches:          batches[crud.Stringify(m["id"])],
		})
	}
	if len(items) == 0 {
		return nil
	}
	if _, err := s.inventoryWrite.AtomicStockUpdate(ctx, plugincaps.StockUpdateRequest{
		TenantID: tenantID, CompanyID: companyID, Items: items,
	}); err != nil {
		return fmt.Errorf("restore stock: %w", err)
	}
	return nil
}

// movementSerials reads the serials a stock movement recorded, which
// inventory joins with ", ".
func movementSerials(v any) []string {
	var out []string
	for _, sn := range strings.Split(crud.Stringify(v), ",") {
		if sn = strings.TrimSpace(sn); sn != "" {
			out = append(out, sn)
		}
	}
	return out
}

// saleStockReference is the reference_type of the stock movements a sale's
// checkout records: inventory files a movement under its movement type when
// the caller names no other reference type.
const saleStockReference = "sale"

// saleStockMovementFilters selects the stock movements the sale's checkout
// recorded, by the (reference_type, reference_id) pair stock movements are
// indexed on. Filtering on reference_id alone read every stock movement of
// the company.
func saleStockMovementFilters(tenantID, companyID, saleID string) map[string]any {
	filters := map[string]any{
		"reference_type": saleStockReference,
		"reference_id":   saleID,
		"__skip_total":   true,
	}
	if tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	return filters
}

// listSaleStockMovements pages through the company's "sale" stock movements
// referencing saleID.
func listSaleStockMovements(
	ctx context.Context,
	repo plugincaps.CRUDPort,
	tenantID, companyID, saleID string,
) ([]map[string]any, error) {
	if repo == nil || strings.TrimSpace(saleID) == "" {
		return nil, nil
	}
	filters := saleStockMovementFilters(tenantID, companyID, saleID)
	filters["movement_type"] = "sale"
	return listAllRows(ctx, repo, "StockMovement", filters)
}

// listAllRows scans by id so repository offset caps cannot repeat pages or
// truncate voids, refunds, or COGS lookups.
func listAllRows(ctx context.Context, repo plugincaps.CRUDPort, entity string, filters map[string]any) ([]map[string]any, error) {
	if repo == nil {
		return nil, nil
	}
	if _, filtered := filters["id"]; filtered {
		return nil, fmt.Errorf("list all %s rows: id filter conflicts with scan cursor", entity)
	}
	const pageSize int32 = pagination.InternalScanBatch
	var all []map[string]any
	lastID := ""
	for {
		pageFilters := pagination.SkipTotal(filters)
		if lastID != "" {
			pageFilters["id"] = map[string]any{"$gt": lastID}
		}
		rows, _, err := repo.List(ctx, entity, pageFilters, pageSize, 0)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			id := strings.TrimSpace(crud.Stringify(row["id"]))
			if id == "" || id <= lastID {
				return nil, fmt.Errorf("list all %s rows: invalid or unordered id", entity)
			}
			lastID = id
		}
		all = append(all, rows...)
		if len(rows) < int(pageSize) {
			return all, nil
		}
	}
}
