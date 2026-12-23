package service

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// backWhereItLeft splits what a credit note puts in stock over the warehouses
// the invoice's goods left from: a serial number or a batch goes where it was,
// untracked units to the line's own warehouse first. What is not on record as
// sent, or left a warehouse that is closed since, goes to the line's own.
func (s *DefaultService) backWhereItLeft(ctx context.Context, scope tenant.ResolvedScope, invoiceID string, items []types.StockUpdateItem) ([]types.StockUpdateItem, error) {
	lots, err := s.sentLots(ctx, scope, invoiceID)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(items, func(item types.StockUpdateItem) bool {
		return slices.ContainsFunc(lots, func(l *stockLot) bool {
			return l.key == bundleKey(item.ProductID, item.VariantID) && l.warehouse != item.WarehouseID
		})
	}) {
		return items, nil
	}
	var out []types.StockUpdateItem
	for _, item := range items {
		if len(item.Batches) > 0 {
			if item.Batches, err = checkedBatches(item.Batches, item.QuantityChange); err != nil {
				return nil, err
			}
		}
		out = splitOverLots(out, item, lots)
	}
	return out, nil
}

// splitOverLots adds the item to out, one line per warehouse its units left
// from, and takes them out of the lots.
func splitOverLots(out []types.StockUpdateItem, item types.StockUpdateItem, lots []*stockLot) []types.StockUpdateItem {
	key := bundleKey(item.ProductID, item.VariantID)
	put := func(warehouse string, quantity float64) *types.StockUpdateItem {
		at := slices.IndexFunc(out, func(o types.StockUpdateItem) bool {
			return bundleKey(o.ProductID, o.VariantID) == key && o.WarehouseID == warehouse
		})
		if at < 0 {
			at = len(out)
			part := item
			part.WarehouseID, part.QuantityChange, part.SerialNumbers, part.Batches = warehouse, 0, nil, nil
			out = append(out, part)
		}
		out[at].QuantityChange = money.Round(out[at].QuantityChange+quantity, money.MaxDecimals)
		return &out[at]
	}
	var from []*stockLot
	for _, home := range []bool{true, false} {
		for _, lot := range lots {
			if lot.key == key && (lot.warehouse == item.WarehouseID) == home {
				from = append(from, lot)
			}
		}
	}
	fill := func(need float64, batch string, named func(*types.StockUpdateItem, float64)) {
		for _, lot := range from {
			part := money.Round(math.Min(need, lot.left), money.MaxDecimals)
			if lot.batch != batch || len(lot.serials) > 0 || part <= 0 {
				continue
			}
			lot.left = money.Round(lot.left-part, money.MaxDecimals)
			need = money.Round(need-part, money.MaxDecimals)
			named(put(lot.warehouse, part), part)
		}
		if need > 0 {
			named(put(item.WarehouseID, need), need)
		}
	}
	rest := item.QuantityChange
	for _, sn := range item.SerialNumbers {
		warehouse := item.WarehouseID
		if at := slices.IndexFunc(from, func(l *stockLot) bool { return slices.Contains(l.serials, sn) }); at >= 0 {
			warehouse = from[at].warehouse
		}
		part := put(warehouse, 1)
		part.SerialNumbers = append(part.SerialNumbers, sn)
		rest--
	}
	for _, b := range item.Batches {
		rest -= b.Quantity
		fill(b.Quantity, b.BatchNumber, func(part *types.StockUpdateItem, quantity float64) {
			b.Quantity = quantity
			part.Batches = append(part.Batches, b)
		})
	}
	fill(money.Round(rest, money.MaxDecimals), "", func(*types.StockUpdateItem, float64) {})
	return out
}

// sentLots are the goods an invoice bills by the open warehouse they left from,
// less what its credit notes put back there.
func (s *DefaultService) sentLots(ctx context.Context, scope tenant.ResolvedScope, invoiceID string) ([]*stockLot, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil || invoiceID == "" {
		return nil, nil
	}
	moves, err := s.shippedMovements(ctx, scope, invoiceID)
	if err != nil {
		return nil, err
	}
	lots, err := movementLots(ctx, scope, moves)
	if err != nil || len(lots) == 0 {
		return nil, err
	}
	ids := map[string]bool{}
	for _, lot := range lots {
		ids[lot.warehouse] = true
	}
	open, _, err := s.Repo().List(ctx, "Warehouse", map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "is_active": true,
		"id": map[string]any{"$in": slices.Sorted(maps.Keys(ids))}, "__skip_total": true,
	}, int32(len(ids)), 0)
	if err != nil {
		return nil, fmt.Errorf("list the warehouses the goods left from: %w", err)
	}
	lots = slices.DeleteFunc(lots, func(l *stockLot) bool {
		return !slices.ContainsFunc(open, func(w map[string]any) bool { return conv.AsString(w["id"]) == l.warehouse })
	})
	rows, err := tx.Query(ctx, `SELECT m.product_id, COALESCE(m.product_variant_id, ''), m.warehouse_id, COALESCE(b.batch_number, ''),
			SUM(COALESCE(c.quantity, m.quantity))::float8
		FROM invoice_stock_documents d
		JOIN stock_movements m ON m.tenant_id = d.tenant_id AND m.company_id = d.company_id
			AND m.reference_id = d.document_id AND m.reference_type = ANY($5)
		LEFT JOIN stock_movement_batches c ON c.stock_movement_id = m.id
		LEFT JOIN batches b ON b.id = c.batch_id
		WHERE d.tenant_id = $1::uuid AND d.company_id = $2 AND d.document_kind = $3 AND d.credited_document_id = $4
		GROUP BY 1, 2, 3, 4`,
		scope.TenantID, scope.CompanyID, invoiceStockDocCreditNote, invoiceID,
		[]string{creditNoteStockReference, creditNoteVoidStockReference})
	if err != nil {
		return nil, fmt.Errorf("read what came back of the invoice: %w", err)
	}
	var product, variant, warehouse, batch string
	var back float64
	if _, err := pgx.ForEachRow(rows, []any{&product, &variant, &warehouse, &batch, &back}, func() error {
		for _, lot := range lots {
			if lot.key != bundleKey(product, variant) || lot.warehouse != warehouse || lot.batch != batch || back <= 0 {
				continue
			}
			part := math.Min(back, lot.left)
			lot.left, back = money.Round(lot.left-part, money.MaxDecimals), money.Round(back-part, money.MaxDecimals)
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read what came back of the invoice: %w", err)
	}
	return lots, nil
}

// shippedMovements are the stock movements of the goods an invoice bills, first
// sent first: its own, and of a delivery it bills the part it bills.
func (s *DefaultService) shippedMovements(ctx context.Context, scope tenant.ResolvedScope, invoiceID string) ([]map[string]any, error) {
	moves, err := s.invoiceMovements(ctx, scope, invoiceStockReference, invoiceID)
	if err != nil {
		return nil, err
	}
	delivered, err := billedDeliveredGoods(ctx, scope, ofInvoice, invoiceID)
	if err != nil {
		return nil, err
	}
	sent := map[string][]map[string]any{}
	for _, g := range delivered {
		if _, read := sent[g.deliveryID]; !read {
			if sent[g.deliveryID], err = s.invoiceMovements(ctx, scope, deliveryStockReference, g.deliveryID); err != nil {
				return nil, err
			}
		}
		for _, m := range sent[g.deliveryID] {
			if conv.AsString(m["product_id"]) == g.productID && conv.AsString(m["product_variant_id"]) == g.variantID {
				billed := maps.Clone(m)
				billed["quantity"] = -math.Min(math.Abs(conv.ToFloat64(m["quantity"])), g.quantity)
				moves = append(moves, billed)
			}
		}
	}
	slices.SortStableFunc(moves, func(a, b map[string]any) int {
		return conv.ToTime(a["created_at"]).Compare(conv.ToTime(b["created_at"]))
	})
	return moves, nil
}

// movementLots are the goods of the movements by place: a batch, the serial
// numbers or the untracked units one movement carried.
func movementLots(ctx context.Context, scope tenant.ResolvedScope, moves []map[string]any) ([]*stockLot, error) {
	ids := make([]string, 0, len(moves))
	for _, m := range moves {
		ids = append(ids, conv.AsString(m["id"]))
	}
	batches, err := movementBatches(ctx, scope, ids)
	if err != nil {
		return nil, err
	}
	var lots []*stockLot
	for _, m := range moves {
		lot := stockLot{
			key:       bundleKey(conv.AsString(m["product_id"]), conv.AsString(m["product_variant_id"])),
			warehouse: conv.AsString(m["warehouse_id"]),
			serials:   splitMovementSerials(m["serial_number"]),
			left:      math.Abs(conv.ToFloat64(m["quantity"])),
		}
		carried := batches[conv.AsString(m["id"])]
		for _, b := range carried {
			part := lot
			part.batch, part.left = b.BatchNumber, b.Quantity
			lots = append(lots, &part)
		}
		if len(carried) == 0 {
			lots = append(lots, &lot)
		}
	}
	return lots, nil
}
