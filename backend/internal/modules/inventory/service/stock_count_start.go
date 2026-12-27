package service

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// StartStockCount lists what the books have in the warehouse, or in the part
// of it that is counted, as lines nobody counted yet.
func (s *DefaultService) StartStockCount(ctx context.Context, req types.StartStockCountRequest) (*types.StartStockCountResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.StartStockCount")
	defer span.End()
	req.WarehouseID, req.BinPrefix, req.CategoryID = strings.TrimSpace(req.WarehouseID), strings.TrimSpace(req.BinPrefix), strings.TrimSpace(req.CategoryID)
	if req.WarehouseID == "" {
		return nil, apperr.Validation("warehouse_id is required")
	}
	req.CountType = cmp.Or(strings.TrimSpace(req.CountType), "full_count")
	if !stockCountTypes[req.CountType] {
		return nil, apperr.Validation("count_type must be full_count, cycle_count or spot_check")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	id, err := clientDocumentID(req.ID)
	if err != nil {
		return nil, err
	}
	if started, err := s.startedStockCount(ctx, resolved, id, req.WarehouseID); err != nil || started != nil {
		return started, err
	}
	part, products, err := s.countedPart(ctx, req)
	if err != nil {
		return nil, err
	}
	var out *types.StartStockCountResponse
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := s.assertWarehouseOwnership(txCtx, resolved.TenantID, resolved.CompanyID, req.WarehouseID); err != nil {
			return err
		}
		number, err := s.docNumber(txCtx, resolved.TenantID, resolved.CompanyID, "stock_count", "SC")
		if err != nil {
			return err
		}
		now := time.Now()
		userID := tenant.FromContext(txCtx).UserID
		row := map[string]any{
			"id": id, "tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "count_number": number,
			"warehouse_id": req.WarehouseID, "count_type": req.CountType, "status": stockCountCounting,
			"counted_at": now, "counted_by": userID, "created_by_id": userID, "notes": strings.TrimSpace(req.Notes),
			"created_at": now, "updated_at": now,
		}
		if part != nil {
			row["part"] = part
		}
		count, err := s.deps.CRUD.Create(txCtx, "StockCount", row)
		if err != nil {
			return err
		}
		lines, err := listCountLines(txCtx, resolved, id, req, products)
		if err != nil {
			return err
		}
		if lines == 0 && part != nil {
			return apperr.Validation("Nothing in this warehouse belongs to the part you chose. Count another part, or all of it.")
		}
		out = &types.StartStockCountResponse{StockCountID: id, CountNumber: number, Status: stockCountCounting, Lines: lines}
		return crud.PublishCreated(txCtx, "StockCount", id, count)
	})
	if err != nil {
		return nil, s.countError(ctx, "stock_count.start", err)
	}
	return out, nil
}

// countError passes on what the caller did wrong and logs the rest.
func (s *DefaultService) countError(ctx context.Context, op string, err error) error {
	if apperr.IsClientStatus(err) {
		return err
	}
	return s.LogInfraError(ctx, op, err)
}

// startedStockCount answers a start sent again with the count it made.
func (s *DefaultService) startedStockCount(ctx context.Context, resolved tenant.ResolvedScope, id, warehouseID string) (*types.StartStockCountResponse, error) {
	rows, _, err := s.deps.CRUD.List(ctx, "StockCount", scopedEntityFilter(resolved, id), 1, 0)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	if conv.AsString(rows[0]["warehouse_id"]) != warehouseID {
		return nil, apperr.Conflict("This count was started for another warehouse.")
	}
	filters := scopedParentFilter(resolved, "stock_count_id", id)
	filters["include_total"] = true
	_, lines, err := s.deps.CRUD.List(ctx, "StockCountItem", filters, 1, 0)
	if err != nil {
		return nil, err
	}
	return &types.StartStockCountResponse{
		StockCountID: id, CountNumber: conv.AsString(rows[0]["count_number"]), Status: conv.AsString(rows[0]["status"]), Lines: lines,
	}, nil
}

// countedPart reads which part of the warehouse is counted: nil for all of
// it, with the products of the category when one was chosen.
func (s *DefaultService) countedPart(ctx context.Context, req types.StartStockCountRequest) (map[string]any, []string, error) {
	if req.CategoryID == "" && req.BinPrefix == "" {
		return nil, nil, nil
	}
	if len([]rune(req.BinPrefix)) > maxBinLength {
		return nil, nil, apperr.Validation("a bin has at most 40 characters")
	}
	part := map[string]any{}
	if req.BinPrefix != "" {
		part["bin_prefix"] = req.BinPrefix
	}
	if req.CategoryID == "" {
		return part, nil, nil
	}
	const maxCategories = 5000
	categories, err := s.catalogLookup.ListCategories(ctx, maxCategories)
	if err != nil {
		return nil, nil, fmt.Errorf("read the categories: %w", err)
	}
	within := map[string]bool{}
	for _, category := range categories {
		if conv.AsString(category["id"]) == req.CategoryID {
			within[req.CategoryID] = true
			part["category_id"], part["category_name"] = req.CategoryID, conv.AsString(category["name"])
		}
	}
	if len(within) == 0 {
		return nil, nil, apperr.Validation("the category was not found")
	}
	for grew := true; grew; {
		grew = false
		for _, category := range categories {
			id := conv.AsString(category["id"])
			if !within[id] && within[conv.AsString(category["parent_id"])] {
				within[id], grew = true, true
			}
		}
	}
	products := []string{}
	for chunk := range slices.Chunk(slices.Sorted(maps.Keys(within)), valuationIDChunk) {
		for offset := int32(0); ; offset += valuationIDChunk {
			rows, _, err := s.catalogLookup.ListProductRecords(ctx, map[string]any{
				"category_id": map[string]any{"$in": chunk}, "__fields": []string{"id"},
			}, valuationIDChunk, offset)
			if err != nil {
				return nil, nil, fmt.Errorf("read the category's products: %w", err)
			}
			for _, row := range rows {
				products = append(products, conv.AsString(row["id"]))
			}
			if len(rows) < valuationIDChunk {
				break
			}
		}
	}
	return part, products, nil
}

// What the books have in the warehouse, one line per product and variant.
const listCountLinesSQL = `INSERT INTO stock_count_items
		(id, tenant_id, company_id, stock_count_id, product_id, product_variant_id, added, counted_quantity, expected_quantity, variance)
	SELECT gen_random_uuid()::text, $1::uuid, $2, $3, l.product_id, l.product_variant_id, FALSE, NULL, NULL, NULL
	FROM stock_levels l
	WHERE l.tenant_id = $1::uuid AND l.company_id = $2 AND l.warehouse_id = $4 AND l.deleted_at IS NULL
		AND ($5::text[] IS NULL OR l.product_id = ANY($5))
		AND ($6 = '' OR EXISTS (
			SELECT 1 FROM product_warehouse_settings b
			WHERE b.tenant_id = l.tenant_id AND b.company_id = l.company_id AND b.warehouse_id = l.warehouse_id AND b.product_id = l.product_id
				AND (b.product_variant_id IS NULL OR b.product_variant_id = l.product_variant_id)
				AND starts_with(LOWER(b.bin_location), LOWER($6))
		))
	GROUP BY l.product_id, l.product_variant_id`

func listCountLines(ctx context.Context, resolved tenant.ResolvedScope, countID string, req types.StartStockCountRequest, products []string) (int64, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return 0, apperr.Internal("list the lines to count: no transaction", nil)
	}
	tag, err := tx.Exec(ctx, listCountLinesSQL, resolved.TenantID, resolved.CompanyID, countID, req.WarehouseID, products, req.BinPrefix)
	if err != nil {
		return 0, fmt.Errorf("list the lines to count: %w", err)
	}
	return tag.RowsAffected(), nil
}
