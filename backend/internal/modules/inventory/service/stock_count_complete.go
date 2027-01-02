package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CompleteStockCount ends the counting: every counted line gets what the books
// held when its shelf was counted and the difference, and the count waits for
// approval, by its approval chain when one covers it, unless the company's
// approval rule asks nobody about it (submitStockCount). A finish sent again
// answers for the one that was made.
func (s *DefaultService) CompleteStockCount(ctx context.Context, req types.CompleteStockCountRequest) (*types.CompleteStockCountResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.CompleteStockCount")
	defer span.End()
	if strings.TrimSpace(req.StockCountID) == "" {
		return nil, apperr.Validation("stock_count_id is required")
	}
	if blank := req.BlankLines; blank != "" && blank != types.BlankLinesKeep && blank != types.BlankLinesZero {
		return nil, apperr.Validation("blank_lines must be keep or zero")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out *types.CompleteStockCountResponse
	err = s.withCountTx(ctx, func(txCtx context.Context, tx db.DBTX) error {
		count, status, err := s.lockStockCount(txCtx, resolved, req.StockCountID)
		if err != nil {
			return err
		}
		// A correction being written by another count has to be in the books
		// before this one is compared with them.
		if err := lockWarehouseCounts(txCtx, resolved, conv.AsString(count["warehouse_id"])); err != nil {
			return err
		}
		items, err := loadStockCountItems(txCtx, s.deps.CRUD, req.StockCountID, resolved)
		if err != nil {
			return err
		}
		counted := countedLines(items)
		out = &types.CompleteStockCountResponse{
			StockCountID: req.StockCountID, Status: stockCountCompleted, Counted: len(counted), NotCounted: len(items) - len(counted),
		}
		if status == stockCountCompleted {
			return nil
		}
		if status == stockCountApproved && conv.AsString(count["approved_by"]) == countRuleApprover {
			out.Status = stockCountApproved
			return nil
		}
		if err := refuseUnlessCounting(status); err != nil {
			return err
		}
		now := time.Now().Truncate(time.Microsecond)
		if blank := len(items) - len(counted); blank > 0 && conv.AsString(count["count_type"]) == "full_count" {
			switch req.BlankLines {
			case "":
				return apperr.Validation(blankLinesMessage(blank))
			case types.BlankLinesZero:
				counted = items
				countBlankLinesAsZero(items, tenant.FromContext(txCtx).UserID, now)
			}
		}
		if len(counted) == 0 {
			return apperr.Validation("Count at least one line first.")
		}
		if err := s.compareWithBooks(txCtx, tx, resolved, conv.AsString(count["warehouse_id"]), counted, now); err != nil {
			return err
		}
		last := time.Time{}
		for _, item := range counted {
			if at := conv.ToTime(item["counted_at"]); at.After(last) {
				last = at
			}
		}
		patch := map[string]any{
			"status": stockCountCompleted, "completed_at": now, "counted_at": last, "counted_by": tenant.FromContext(txCtx).UserID, "updated_at": now,
		}
		if notes := strings.TrimSpace(req.Notes); notes != "" {
			patch["notes"] = notes
		}
		updated, err := s.deps.CRUD.Update(txCtx, "StockCount", req.StockCountID, patch)
		if err != nil {
			return err
		}
		out.Counted, out.NotCounted = len(counted), len(items)-len(counted)
		asked, approved, err := s.submitStockCount(txCtx, resolved, count, updated)
		if approved {
			out.Status = stockCountApproved
		}
		if !s.countIsBlind(txCtx) {
			out.ApprovalNote = asked.note()
		}
		return err
	})
	if err != nil {
		return nil, s.countError(ctx, "stock_count.complete", err)
	}
	return out, nil
}

func blankLinesMessage(blank int) string {
	if blank == 1 {
		return "One line is not counted yet. Count it, count it as 0, or leave its stock as it is."
	}
	return fmt.Sprintf("%d lines are not counted yet. Count them, count them as 0, or leave their stock as it is.", blank)
}

// countedLines are the lines somebody counted.
func countedLines(items []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if !lineNotCounted(item) {
			out = append(out, item)
		}
	}
	return out
}

func countBlankLinesAsZero(items []map[string]any, userID string, now time.Time) {
	for _, item := range items {
		if lineNotCounted(item) {
			item["counted_quantity"], item["counted_at"], item["counted_by"] = 0.0, now, userID
		}
	}
}

// compareWithBooks works out what the books held of each counted line and its
// difference, and stores both.
func (s *DefaultService) compareWithBooks(ctx context.Context, tx db.DBTX, resolved tenant.ResolvedScope, warehouseID string, lines []map[string]any, now time.Time) error {
	loc := companyday.Location(ctx, s.deps.CRUD, resolved.CompanyID)
	keys := make([]types.StockKey, len(lines))
	counted := make([]countedItem, len(lines))
	for i, line := range lines {
		keys[i] = types.StockKey{ProductID: conv.AsString(line["product_id"]), VariantID: conv.AsString(line["product_variant_id"]), WarehouseID: warehouseID}
		counted[i] = countedItem{keys[i], conv.ToTime(line["counted_at"])}
	}
	tracking, err := s.countTracking(ctx, resolved, keys)
	if err != nil {
		return err
	}
	// The books' quantity, serial numbers and batches of a tracked item are
	// read one after the other: nothing may move it in between. Serials first,
	// then stock: matches postStockCount and AtomicStockUpdate so concurrent
	// sales/transfers lock in the same order without deadlocking.
	var tracked []stockMutationCommand
	var serials []string
	for i, line := range lines {
		key := keys[i]
		t := tracking[key]
		if t.serial || t.batch {
			tracked = append(tracked, stockMutationCommand{ProductID: key.ProductID, VariantID: key.VariantID, WarehouseID: warehouseID})
		}
		if t.serial {
			serials = append(serials, storedSerials(line)...)
		}
	}
	if _, err := s.lockSerials(ctx, resolved, serials); err != nil {
		return err
	}
	if _, err := s.batchLockStockLevels(ctx, resolved.TenantID, resolved.CompanyID, tracked); err != nil {
		return err
	}
	expected, err := stockAtCount(ctx, tx, resolved, counted, loc)
	if err != nil {
		return err
	}
	differences := make([]*string, len(lines))
	for i, line := range lines {
		quantity := conv.ToFloat64(line["counted_quantity"])
		line["expected_quantity"], line["variance"] = expected[i], money.Round(quantity-expected[i], money.MaxDecimals)
		if t := tracking[keys[i]]; t.serial || t.batch {
			if differences[i], err = s.trackedDifference(ctx, tx, resolved, counted[i], t, line, loc); err != nil {
				return err
			}
		}
	}
	return saveComparedLines(ctx, tx, resolved, lines, differences, now)
}

// trackedDifference compares the units named on a line with the books' and
// returns the difference as it is stored.
func (s *DefaultService) trackedDifference(ctx context.Context, q db.DBTX, resolved tenant.ResolvedScope, item countedItem, tracking productTracking, line map[string]any, loc *time.Location) (*string, error) {
	serials, batches, quantity := storedSerials(line), storedBatches(line), conv.ToFloat64(line["counted_quantity"])
	if _, _, _, err := readCountedUnits(tracking, serials, batches, &quantity); err != nil {
		// The item was given serial numbers or batches after it was counted.
		return nil, err
	}
	books, err := unitsAtCount(ctx, q, resolved, item, tracking, loc)
	if err != nil {
		return nil, err
	}
	difference := unitDifference(serials, batches, books)
	if err := s.checkFoundSerials(ctx, resolved, item.key, tracking.name, difference.SerialsFound); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(difference)
	if err != nil {
		return nil, fmt.Errorf("store a stock count's differences: %w", err)
	}
	encoded := string(raw)
	return &encoded, nil
}

const saveComparedLinesSQL = `UPDATE stock_count_items i
	SET counted_quantity = v.counted, counted_at = v.counted_at, counted_by = v.counted_by,
		expected_quantity = v.expected, variance = v.variance, differences = v.differences::jsonb, updated_at = $3
	FROM unnest($4::text[], $5::float8[], $6::timestamptz[], $7::text[], $8::float8[], $9::float8[], $10::text[])
		AS v(id, counted, counted_at, counted_by, expected, variance, differences)
	WHERE i.id = v.id AND i.tenant_id = $1::uuid AND i.company_id = $2`

func saveComparedLines(ctx context.Context, tx db.DBTX, resolved tenant.ResolvedScope, lines []map[string]any, differences []*string, now time.Time) error {
	const chunk = 1000
	for start := 0; start < len(lines); start += chunk {
		part := lines[start:min(start+chunk, len(lines))]
		ids, by := make([]string, len(part)), make([]string, len(part))
		counted, expected, variance := make([]float64, len(part)), make([]float64, len(part)), make([]float64, len(part))
		at := make([]time.Time, len(part))
		for i, line := range part {
			ids[i], by[i], at[i] = conv.AsString(line["id"]), conv.AsString(line["counted_by"]), conv.ToTime(line["counted_at"])
			counted[i], expected[i], variance[i] = conv.ToFloat64(line["counted_quantity"]), conv.ToFloat64(line["expected_quantity"]), conv.ToFloat64(line["variance"])
		}
		if _, err := tx.Exec(ctx, saveComparedLinesSQL, resolved.TenantID, resolved.CompanyID, now,
			ids, counted, at, by, expected, variance, slices.Clone(differences[start:start+len(part)])); err != nil {
			return fmt.Errorf("store a stock count's differences: %w", err)
		}
	}
	return nil
}
