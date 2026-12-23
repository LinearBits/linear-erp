package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/itemunits"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) CreateStockCount(ctx context.Context, req types.CreateStockCountRequest) (*types.CreateStockCountResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.CreateStockCount")
	defer span.End()
	if req.WarehouseID == "" {
		return nil, apperr.Validation("warehouse_id is required")
	}
	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}
	id, err := clientDocumentID(req.ID)
	if err != nil {
		return nil, err
	}
	if status, found, err := s.recordedStatus(ctx, resolved, "StockCount", id); err != nil {
		return nil, err
	} else if found {
		return &types.CreateStockCountResponse{StockCountID: id, WarehouseID: req.WarehouseID, Status: status}, nil
	}
	// A count is recorded complete (every line counted, awaiting approval);
	// only approveStockCount applies it to stock. Its lines are written once,
	// so there is no partly entered draft to come back to.
	status := "completed"
	if raw := strings.ToLower(strings.TrimSpace(req.Status)); raw != "" && raw != "completed" {
		return nil, apperr.Validation("a stock count is recorded complete; approve it to apply it")
	}
	now := time.Now()
	countedBy := tenant.FromContext(ctx).UserID
	data := map[string]any{
		"id":           id,
		"warehouse_id": req.WarehouseID,
		"counted_by":   countedBy,
		"notes":        req.Notes,
		"status":       status,
		"tenant_id":    resolved.TenantID,
		"company_id":   resolved.CompanyID,
		"created_at":   now,
		"updated_at":   now,
	}
	loc := companyday.Location(ctx, s.deps.CRUD, resolved.CompanyID)
	// A count without a date was counted when it is recorded.
	data["counted_at"] = now
	if countedAt := strings.TrimSpace(req.CountedAt); countedAt != "" {
		t, parseErr := parseMovementTime(countedAt, now, loc)
		if parseErr != nil {
			return nil, apperr.Validation("counted_at must be a date or RFC3339 timestamp")
		}
		data["counted_at"] = t
	}
	if req.CountType != "" {
		data["count_type"] = req.CountType
	}
	snapshot, err := stockCountSnapshot(req.SnapshotAt, now)
	if err != nil {
		return nil, err
	}
	repo := s.deps.CRUD
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.assertWarehouseOwnership(txCtx, resolved.TenantID, resolved.CompanyID, req.WarehouseID); err != nil {
			return err
		}
		number, err := s.docNumber(txCtx, resolved.TenantID, resolved.CompanyID, "stock_count", "SC")
		if err != nil {
			return err
		}
		data["count_number"] = number
		if _, err := repo.Create(txCtx, "StockCount", data); err != nil {
			return err
		}
		seen := map[types.StockKey]bool{}
		var lines []stockMutationCommand
		var rows []map[string]any
		for _, item := range req.Items {
			row, rowErr := s.stockCountItemRow(txCtx, resolved, id, req.WarehouseID, item, snapshot, now, loc)
			if rowErr != nil {
				return rowErr
			}
			if row == nil {
				if status == "completed" {
					return apperr.Validation("each completed stock count line needs a product and counted quantity")
				}
				continue
			}
			key := types.StockKey{
				ProductID:   conv.AsString(row["product_id"]),
				VariantID:   conv.AsString(row["product_variant_id"]),
				WarehouseID: req.WarehouseID,
			}
			if seen[key] {
				return apperr.Validation("a stock count can count each product and variant only once")
			}
			seen[key] = true
			lines = append(lines, stockMutationCommand{ProductID: key.ProductID, VariantID: key.VariantID})
			if _, err := repo.Create(txCtx, "StockCountItem", row); err != nil {
				return err
			}
			rows = append(rows, row)
		}
		// Approval cannot say which serials or batches a difference moves:
		// the counter hears it now, not the approver later.
		differences, err := stockCountVarianceLines(rows, req.WarehouseID)
		if err != nil {
			return err
		}
		if err := s.refuseTrackedLines(txCtx, "a stock count difference", differences); err != nil {
			return err
		}
		// A style is counted by its sizes and colours, as it is stocked.
		if err := requireVariantForStyles(txCtx, s.stockFacts, resolved.TenantID, lines); err != nil {
			return err
		}
		return s.submitStockCount(txCtx, resolved, data)
	})
	if err != nil {
		if apperr.IsClientStatus(err) {
			return nil, err
		}
		return nil, s.LogInfraError(ctx, "stock_count.create", err)
	}
	return &types.CreateStockCountResponse{
		StockCountID: id,
		WarehouseID:  req.WarehouseID,
		Status:       status,
	}, nil
}

// stockCountSnapshot is when the count sheet was loaded: now when not given,
// never in the future, and at most a week back (a sheet older than that is
// loaded again).
func stockCountSnapshot(raw string, now time.Time) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return now, nil
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, apperr.Validation("snapshot_at must be an RFC3339 timestamp")
	}
	if t.After(now) {
		return now, nil
	}
	if now.Sub(t) > 7*24*time.Hour {
		return time.Time{}, apperr.Validation("this count sheet was loaded more than a week ago; load the items again")
	}
	return t, nil
}

// lineCountedAt is when a line's shelf was counted: the time the counter
// entered it (the line's counted_at) when the sheet sends one, else when the
// sheet was loaded; never before the sheet was loaded nor after now.
func lineCountedAt(item map[string]any, snapshot, now time.Time) time.Time {
	raw := strings.TrimSpace(conv.AsString(item["counted_at"]))
	if raw == "" {
		return snapshot
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	switch {
	case err != nil || t.Before(snapshot):
		return snapshot
	case t.After(now):
		return now
	}
	return t
}

// expectedAtCount is what the books held of key when its shelf was counted
// (at): the on-hand now less what moved since. Both come from one statement,
// so a sale committing while the count is saved is in both or in neither.
// Another count's variances are left out of what moved: they corrected the
// books to the shelf, they did not move goods, so a line counted after them
// expects what the books now say.
//
// What moved since is judged by when it moved (moved_at), not when it was
// entered: a receipt entered after the count but dated before it was already
// on the shelf. A movement dated by day only (moved_at at the company's
// midnight) on the count's own day cannot say whether it came before or after
// the count, so for it the time it was entered decides.
func (s *DefaultService) expectedAtCount(ctx context.Context, resolved tenant.ResolvedScope, key types.StockKey, at time.Time, loc *time.Location) (float64, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		level, err := s.stockLevel(ctx, resolved, key)
		if err != nil || level == nil {
			return 0, err
		}
		return level.QuantityOnHand, nil
	}
	var expected float64
	err := tx.QueryRow(ctx, `SELECT (
			COALESCE((SELECT SUM(quantity_on_hand) FROM stock_levels
				WHERE tenant_id = $1::uuid AND company_id = $2 AND warehouse_id = $3 AND product_id = $4
					AND COALESCE(product_variant_id, '') = $5 AND deleted_at IS NULL), 0)
			- COALESCE((SELECT SUM(quantity) FROM stock_movements
				WHERE tenant_id = $1::uuid AND company_id = $2 AND warehouse_id = $3 AND product_id = $4
					AND COALESCE(product_variant_id, '') = $5 AND deleted_at IS NULL
					AND (COALESCE(moved_at, created_at) > $6 OR (moved_at = $7 AND created_at > $6))
					AND COALESCE(reference_type, '') <> 'stock_count'), 0)
		)::float8`, resolved.TenantID, resolved.CompanyID, key.WarehouseID, key.ProductID, key.VariantID, at, countDayStart(at, loc)).Scan(&expected)
	if err != nil {
		return 0, fmt.Errorf("stock when the shelf was counted: %w", err)
	}
	return expected, nil
}

// countDayStart is the company's midnight on the day of at: where a movement
// dated by day only (a backdated receipt or return) sits.
func countDayStart(at time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	local := at.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
}

// stockCountItemRow builds a stock_count_items row. The expected quantity is
// the warehouse's on-hand when the line's shelf was counted (lineCountedAt,
// at the latest when the sheet was loaded), read on the server (the client's
// copy may be stale or missing). The variance applied on approval is then
// exactly counted minus what the shelf held when it was counted, and sales
// during the count stay sold: a shelf counted at 15:00 after a sale at 11:00
// expects what was left after the sale.
func (s *DefaultService) stockCountItemRow(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	countID, warehouseID string,
	item map[string]any,
	snapshot, now time.Time,
	loc *time.Location,
) (map[string]any, error) {
	productID := conv.AsString(item["product_id"])
	if productID == "" {
		if item["counted_quantity"] != nil {
			return nil, apperr.Validation("stock count line needs a product")
		}
		return nil, nil
	}
	packed, err := s.countedPacks(ctx, item)
	if err != nil {
		return nil, err
	}
	rawCounted, ok := item["counted_quantity"]
	if !ok || rawCounted == nil {
		return nil, nil
	}
	counted, valid := conv.AsFloat64(rawCounted)
	if !valid || counted < 0 || !plugincaps.StockQuantityFitsScale(counted) {
		return nil, apperr.Validation("counted quantities must be zero or greater, with at most 4 decimals")
	}
	variantID := conv.AsString(item["product_variant_id"])
	if variantID == "" {
		variantID = conv.AsString(item["variant_id"])
	}
	key := types.StockKey{ProductID: productID, VariantID: variantID, WarehouseID: warehouseID}
	expected, err := s.expectedAtCount(ctx, resolved, key, lineCountedAt(item, snapshot, now), loc)
	if err != nil {
		return nil, err
	}
	expected = money.Round(expected, money.MaxDecimals)
	if _, valid := conv.AsFloat64(expected); !valid {
		return nil, apperr.Validation("stock count has an invalid expected quantity")
	}
	variance, valid := conv.AsFloat64(money.Round(counted-expected, money.MaxDecimals))
	if !valid {
		return nil, apperr.Validation("stock count variance exceeds the supported range")
	}
	row := map[string]any{
		"id":                uuid.New().String(),
		"tenant_id":         resolved.TenantID,
		"company_id":        resolved.CompanyID,
		"stock_count_id":    countID,
		"product_id":        productID,
		"expected_quantity": expected,
		"counted_quantity":  counted,
		"variance":          variance,
		"created_at":        now,
		"updated_at":        now,
	}
	if variantID != "" {
		row["product_variant_id"] = variantID
	}
	if notes := conv.AsString(item["notes"]); notes != "" {
		row["notes"] = notes
	}
	if packed.Used() {
		row[packs.FieldUnit], row[packs.FieldSize], row[packs.FieldQuantity] = packed.Unit, packed.Size, packed.Quantity
	}
	return row, nil
}

// countedPacks reads what of a line was counted in packs and makes its
// counted_quantity the whole of it: the packs plus the loose_quantity counted
// next to them.
func (s *DefaultService) countedPacks(ctx context.Context, item map[string]any) (packs.Packs, error) {
	p, err := packs.FromLine(item)
	if err != nil || !p.Used() {
		return packs.Packs{}, err
	}
	p, err = itemunits.Resolve(ctx, s.deps.CRUD, itemunits.Item{
		ProductID: conv.AsString(item["product_id"]),
		VariantID: conv.AsString(conv.FirstNonNil(item["product_variant_id"], item["variant_id"])),
	}, p)
	if err != nil {
		return packs.Packs{}, err
	}
	loose, ok := 0.0, true
	if raw := item["loose_quantity"]; raw != nil {
		loose, ok = conv.AsFloat64(raw)
	}
	if !ok || loose < 0 || !plugincaps.StockQuantityFitsScale(loose) {
		return packs.Packs{}, apperr.Validation("the pieces counted outside packs must be zero or greater, with at most 4 decimals")
	}
	counted := money.Round(p.Units()+loose, money.MaxDecimals)
	if sent, given := conv.AsFloat64(item["counted_quantity"]); given && item["counted_quantity"] != nil && money.Round(sent, money.MaxDecimals) != counted {
		return packs.Packs{}, apperr.Conflict(p.Label() + " and the loose pieces do not add up to the counted quantity; check the pack and count the line again")
	}
	item["counted_quantity"] = counted
	return p, nil
}

func (s *DefaultService) GetWarehouseStock(ctx context.Context, req types.GetWarehouseStockRequest) (*types.GetWarehouseStockResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetWarehouseStock")
	defer span.End()
	if req.WarehouseID == "" {
		return nil, apperr.Validation("warehouse_id is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)
	size := req.Size
	if size <= 0 {
		size = 100
	}
	paging := pagination.Resolve(req.Page, size)
	// A count sheet uses the time at which its stock was read as snapshot_at.
	asOf := time.Now()
	filters := map[string]any{"warehouse_id": req.WarehouseID, "include_total": true}
	if resolved.CompanyID != "" {
		filters["company_id"] = resolved.CompanyID
	}
	if req.ProductID != "" {
		filters["product_id"] = req.ProductID
	}
	items, total, err := s.StockLevels().List(ctx, filters, paging.Size, paging.Offset)
	if err != nil {
		return nil, s.LogInfraError(ctx, "stock_count.list_levels", err)
	}
	blind := s.countIsBlind(ctx)
	typed := make([]types.StockLevelResponse, 0, len(items))
	for _, row := range items {
		if blind {
			typed = append(typed, types.StockLevelResponse{
				ProductID:   conv.AsString(row["product_id"]),
				VariantID:   conv.AsString(row["product_variant_id"]),
				WarehouseID: conv.AsString(row["warehouse_id"]),
				UOM:         conv.AsString(row["uom"]),
			})
			continue
		}
		typed = append(typed, types.StockLevelResponse{
			ProductID:         conv.AsString(row["product_id"]),
			VariantID:         conv.AsString(row["product_variant_id"]),
			WarehouseID:       conv.AsString(row["warehouse_id"]),
			QuantityOnHand:    conv.ToFloat64(row["quantity_on_hand"]),
			QuantityAvailable: conv.ToFloat64(row["quantity_available"]),
			QuantityReserved:  conv.ToFloat64(row["quantity_reserved"]),
			UOM:               conv.AsString(row["uom"]),
		})
	}
	return &types.GetWarehouseStockResponse{Items: typed, Total: total, AsOf: asOf, Blind: blind}, nil
}
