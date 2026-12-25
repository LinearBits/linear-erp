package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	defaultSheetPage = 500
	maxSheetPage     = 1000
	// A save that was still open when the caller last read shows up with an
	// earlier time than that read.
	sheetChangeOverlap = 30 * time.Second
)

const countProgressSQL = `SELECT COUNT(*), COUNT(*) FILTER (WHERE counted_at IS NOT NULL OR added IS NULL)
	FROM stock_count_items WHERE tenant_id = $1::uuid AND company_id = $2 AND stock_count_id = $3 AND deleted_at IS NULL`

// GetStockCountSheet reads a count and a page of its lines, or only the lines
// that changed since an earlier read, for people counting it together.
func (s *DefaultService) GetStockCountSheet(ctx context.Context, req types.GetStockCountSheetRequest) (*types.GetStockCountSheetResponse, error) {
	var since time.Time
	if raw := strings.TrimSpace(req.ChangedSince); raw != "" {
		at, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return nil, apperr.Validation("changed_since must be an RFC3339 timestamp")
		}
		since = at.Add(-sheetChangeOverlap)
	}
	size := req.Size
	if size <= 0 {
		size = defaultSheetPage
	}
	size = min(size, maxSheetPage)
	ctx, resolved, q, err := s.companyReader(ctx)
	if err != nil {
		return nil, err
	}
	out := &types.GetStockCountSheetResponse{AsOf: time.Now(), Blind: s.countIsBlind(ctx)}
	count, err := s.stockCountRow(ctx, resolved, req.StockCountID)
	if err != nil {
		return nil, err
	}
	out.StockCountID, out.CountNumber = conv.AsString(count["id"]), conv.AsString(count["count_number"])
	out.WarehouseID, out.CountType = conv.AsString(count["warehouse_id"]), conv.AsString(count["count_type"])
	out.Status, out.Notes = conv.AsString(count["status"]), conv.AsString(count["notes"])
	out.StartedAt = conv.ToTime(count["created_at"])
	if part, ok := count["part"].(map[string]any); ok {
		out.Part = types.StockCountPart{
			CategoryID: conv.AsString(part["category_id"]), CategoryName: conv.AsString(part["category_name"]), BinPrefix: conv.AsString(part["bin_prefix"]),
		}
	}
	if err := q.QueryRow(ctx, countProgressSQL, resolved.TenantID, resolved.CompanyID, out.StockCountID).Scan(&out.Total, &out.Counted); err != nil {
		return nil, s.LogInfraError(ctx, "stock_count.sheet", err)
	}
	filters := scopedParentFilter(resolved, "stock_count_id", out.StockCountID)
	if after := strings.TrimSpace(req.After); after != "" {
		filters["id"] = map[string]any{"$gt": after}
	}
	if !since.IsZero() {
		filters["updated_at"] = map[string]any{"$gt": since}
	}
	rows, err := s.deps.CRUD.ListData(ctx, "StockCountItem", filters, int32(size+1), 0)
	if err != nil {
		return nil, s.LogInfraError(ctx, "stock_count.sheet", err)
	}
	if len(rows) > size {
		rows = rows[:size]
		out.Next = conv.AsString(rows[size-1]["id"])
	}
	keys, people := make([]types.StockKey, len(rows)), make([]string, 0, len(rows))
	for i, row := range rows {
		keys[i] = types.StockKey{ProductID: conv.AsString(row["product_id"]), VariantID: conv.AsString(row["product_variant_id"]), WarehouseID: out.WarehouseID}
		people = append(people, conv.AsString(row["counted_by"]))
	}
	tracking, err := s.countTracking(ctx, resolved, keys)
	if err != nil {
		return nil, s.LogInfraError(ctx, "stock_count.sheet", err)
	}
	loc := companyday.Location(ctx, s.deps.CRUD, resolved.CompanyID)
	if out.Lines, err = s.sheetLines(ctx, q, resolved, out.WarehouseID, rows, tracking, loc, out.Blind); err != nil {
		return nil, s.LogInfraError(ctx, "stock_count.sheet", err)
	}
	if out.People, err = countPeople(ctx, q, resolved, people); err != nil {
		return nil, s.LogInfraError(ctx, "stock_count.sheet", err)
	}
	return out, nil
}

func (s *DefaultService) stockCountRow(ctx context.Context, resolved tenant.ResolvedScope, id string) (map[string]any, error) {
	if strings.TrimSpace(id) == "" {
		return nil, apperr.Validation("stock_count_id is required")
	}
	rows, err := s.deps.CRUD.ListData(ctx, "StockCount", scopedEntityFilter(resolved, id), 1, 0)
	if err != nil {
		return nil, s.LogInfraError(ctx, "stock_count.read", err)
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound("stock_count", id)
	}
	return rows[0], nil
}

// sheetLines are stored count lines as the sheet shows them. What the books
// held is worked out for each at its own time, and left out of a blind count.
func (s *DefaultService) sheetLines(ctx context.Context, q db.DBTX, resolved tenant.ResolvedScope, warehouseID string, rows []map[string]any,
	tracking map[types.StockKey]productTracking, loc *time.Location, blind bool,
) ([]types.StockCountLine, error) {
	now := time.Now()
	out, items := make([]types.StockCountLine, len(rows)), make([]countedItem, len(rows))
	for i, row := range rows {
		key := types.StockKey{ProductID: conv.AsString(row["product_id"]), VariantID: conv.AsString(row["product_variant_id"]), WarehouseID: warehouseID}
		line := types.StockCountLine{
			ProductID: key.ProductID, VariantID: key.VariantID, Notes: conv.AsString(row["notes"]), Added: conv.ToBool(row["added"]),
			TracksSerials: tracking[key].serial, TracksBatches: tracking[key].batch,
		}
		items[i] = countedItem{key, now}
		if !lineNotCounted(row) {
			quantity, at := conv.ToFloat64(row["counted_quantity"]), conv.ToTime(row["counted_at"])
			line.CountedQuantity, line.CountedBy = &quantity, conv.AsString(row["counted_by"])
			line.SerialNumbers, line.Batches = storedSerials(row), storedBatches(row)
			line.UnitOfMeasure, line.UnitsPerPack, line.PackQuantity = conv.AsString(row[packs.FieldUnit]), conv.ToFloat64(row[packs.FieldSize]), conv.ToFloat64(row[packs.FieldQuantity])
			if !at.IsZero() {
				line.CountedAt, items[i].at = &at, at
			}
		}
		out[i] = line
	}
	if blind || len(rows) == 0 {
		return out, nil
	}
	held, err := stockAtCount(ctx, q, resolved, items, loc)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Expected = &held[i]
	}
	return out, nil
}

func storedSerials(row map[string]any) []string {
	var out []string
	readStoredList(row["serial_numbers"], &out)
	return out
}

func storedBatches(row map[string]any) []types.CountedBatch {
	var out []types.CountedBatch
	readStoredList(row["batches"], &out)
	return out
}

// readStoredList reads a JSON list column, whichever shape the row carries it in.
func readStoredList(value, into any) {
	if value == nil {
		return
	}
	if raw, err := json.Marshal(value); err == nil {
		_ = json.Unmarshal(raw, into)
	}
}

// countPeople names the people who counted, by user id.
func countPeople(ctx context.Context, q db.DBTX, resolved tenant.ResolvedScope, ids []string) (map[string]string, error) {
	people := map[string]string{}
	slices.Sort(ids)
	ids = slices.DeleteFunc(slices.Compact(ids), func(id string) bool { return id == "" })
	if len(ids) == 0 {
		return people, nil
	}
	rows, err := q.Query(ctx, `SELECT id, COALESCE(NULLIF(full_name, ''), split_part(email, '@', 1), '') FROM workspace_members
		WHERE tenant_id = $1::uuid AND id::text = ANY($2)`, resolved.TenantID, ids)
	if err != nil {
		return nil, fmt.Errorf("name who counted: %w", err)
	}
	var id, name string
	if _, err := pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		people[id] = name
		return nil
	}); err != nil {
		return nil, fmt.Errorf("name who counted: %w", err)
	}
	return people, nil
}

// GetStockCountUnits is what the books say of a tracked item in the counted
// warehouse now: the units to look for.
func (s *DefaultService) GetStockCountUnits(ctx context.Context, req types.GetStockCountUnitsRequest) (*types.GetStockCountUnitsResponse, error) {
	if strings.TrimSpace(req.ProductID) == "" {
		return nil, apperr.Validation("product_id is required")
	}
	ctx, resolved, q, err := s.companyReader(ctx)
	if err != nil {
		return nil, err
	}
	count, err := s.stockCountRow(ctx, resolved, req.StockCountID)
	if err != nil {
		return nil, err
	}
	key := types.StockKey{ProductID: strings.TrimSpace(req.ProductID), VariantID: strings.TrimSpace(req.VariantID), WarehouseID: conv.AsString(count["warehouse_id"])}
	tracking, err := s.countTracking(ctx, resolved, []types.StockKey{key})
	if err != nil {
		return nil, s.LogInfraError(ctx, "stock_count.units", err)
	}
	out := &types.GetStockCountUnitsResponse{
		TracksSerials: tracking[key].serial, TracksBatches: tracking[key].batch,
		SerialNumbers: []string{}, Batches: []types.CountedBatch{}, Blind: s.countIsBlind(ctx),
	}
	units, err := unitsAtCount(ctx, q, resolved, countedItem{key, time.Now()}, tracking[key], companyday.Location(ctx, s.deps.CRUD, resolved.CompanyID))
	if err != nil {
		return nil, s.LogInfraError(ctx, "stock_count.units", err)
	}
	if !out.Blind {
		for serial := range units.serials {
			out.SerialNumbers = append(out.SerialNumbers, serial)
		}
		slices.Sort(out.SerialNumbers)
	}
	for _, batch := range units.batches {
		if out.Blind {
			batch.Quantity = 0
		} else if batch.Quantity == 0 {
			continue
		}
		out.Batches = append(out.Batches, batch)
	}
	slices.SortFunc(out.Batches, func(a, b types.CountedBatch) int { return strings.Compare(a.BatchNumber, b.BatchNumber) })
	return out, nil
}
