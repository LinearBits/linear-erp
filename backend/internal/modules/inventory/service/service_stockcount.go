package service

import (
	"context"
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
	// A count recorded in one go is complete (every line counted, awaiting
	// approval); only approveStockCount applies it to stock. One that is worked
	// on over time is started with StartStockCount.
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
	data["counted_at"], data["completed_at"] = now, now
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
	var note string
	var approved bool
	err = db.WithReadCommittedTx(ctx, s.txMgr, func(txCtx context.Context, _ db.Tx) error {
		if err := s.assertWarehouseOwnership(txCtx, resolved.TenantID, resolved.CompanyID, req.WarehouseID); err != nil {
			return err
		}
		if err := lockWarehouseCounts(txCtx, resolved, req.WarehouseID); err != nil {
			return err
		}
		data["completed_at"] = time.Now()
		number, err := s.docNumber(txCtx, resolved.TenantID, resolved.CompanyID, "stock_count", "SC")
		if err != nil {
			return err
		}
		data["count_number"] = number
		count, err := repo.Create(txCtx, "StockCount", data)
		if err != nil {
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
		// A tracked item's difference has to name its serials or batches, which
		// a sheet does (stock_count_sheet.go): the counter hears it now, not
		// the approver later.
		differ, err := stockCountVarianceLines(rows, req.WarehouseID)
		if err != nil {
			return err
		}
		if err := s.refuseTrackedLines(txCtx, "a stock count difference", differ); err != nil {
			return err
		}
		// A style is counted by its sizes and colours, as it is stocked.
		if err := requireVariantForStyles(txCtx, s.stockFacts, resolved.TenantID, lines); err != nil {
			return err
		}
		var asked policyApproval
		asked, approved, err = s.submitStockCount(txCtx, resolved, nil, count)
		if !s.countIsBlind(txCtx) {
			note = asked.note()
		}
		return err
	})
	if err != nil {
		if apperr.IsClientStatus(err) {
			return nil, err
		}
		return nil, s.LogInfraError(ctx, "stock_count.create", err)
	}
	if approved {
		status = stockCountApproved
	}
	return &types.CreateStockCountResponse{
		StockCountID: id,
		WarehouseID:  req.WarehouseID,
		Status:       status,
		ApprovalNote: note,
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

// countableQuantity is a quantity a shelf can hold.
func countableQuantity(quantity float64) bool {
	return quantity >= 0 && plugincaps.StockQuantityFitsScale(quantity)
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
	if !valid || !countableQuantity(counted) {
		return nil, apperr.Validation("counted quantities must be zero or greater, with at most 4 decimals")
	}
	variantID := conv.AsString(item["product_variant_id"])
	if variantID == "" {
		variantID = conv.AsString(item["variant_id"])
	}
	key := types.StockKey{ProductID: productID, VariantID: variantID, WarehouseID: warehouseID}
	countedAt := lineCountedAt(item, snapshot, now)
	held, err := s.stockAtCount(ctx, resolved, []countedItem{{key, countedAt}}, loc)
	if err != nil {
		return nil, err
	}
	expected := held[0]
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
		"counted_at":        countedAt,
		"counted_by":        tenant.FromContext(ctx).UserID,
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
