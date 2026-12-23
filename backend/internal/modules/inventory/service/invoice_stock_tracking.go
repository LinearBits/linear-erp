package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// serialSold is a unit with a customer: sold at the till (sale_id) or on an
// invoice (invoice_id).
const serialSold = "sold"

// documentPicks are the units an invoice or credit note line names.
type documentPicks struct {
	SerialNumbers []string                `json:"serial_numbers"`
	Batches       []plugincaps.StockBatch `json:"batches"`
}

func creditedInvoiceID(note map[string]any) string {
	return strings.TrimSpace(conv.AsString(note["credited_invoice_id"]))
}

// checkDocumentPicks refuses a line that does not say which serials or batches
// it moves: the units would change without the records a later sale picks from.
// The batches themselves are checked where they move (moveStockBatches).
// unnamed are the products that left without anybody recording which units:
// they come back as a quantity.
func (s *DefaultService) checkDocumentPicks(ctx context.Context, items []types.StockUpdateItem, unnamed map[types.StockKey]bool) error {
	listed := map[string]bool{}
	for i := range items {
		item := &items[i]
		t, err := s.trackingOf(ctx, item.ProductID, item.VariantID)
		if err != nil {
			return err
		}
		if item.SerialNumbers, err = cleanSerials(item.SerialNumbers); err != nil {
			return err
		}
		units, serials := math.Abs(item.QuantityChange), len(item.SerialNumbers)
		if serials == 0 && len(item.Batches) == 0 && unnamed[types.StockKey{ProductID: item.ProductID, VariantID: item.VariantID}] {
			continue
		}
		switch {
		case t.serial && math.Abs(units-float64(serials)) > trackingEpsilon:
			return apperr.Validation(fmt.Sprintf("%s is tracked by serial number: choose %v serial number(s) for it, %d chosen", t.name, units, serials))
		case !t.serial && serials > 0:
			return apperr.Validation(t.name + " is not tracked by serial number; remove the serial numbers from its line")
		case t.batch && len(item.Batches) == 0:
			return apperr.Validation(fmt.Sprintf("%s is tracked by batch: choose the batches for its %v unit(s)", t.name, units))
		case !t.batch && len(item.Batches) > 0:
			return apperr.Validation(t.name + " is not tracked by batch; remove the batches from its line")
		}
		for _, sn := range item.SerialNumbers {
			if listed[sn] {
				return apperr.Validation("serial number " + sn + " is on more than one line")
			}
			listed[sn] = true
		}
	}
	return nil
}

// shippedWithoutPicks are the products the invoice, or a delivery it bills,
// shipped with no serial or batch on record: from before invoices named them, or before the product was
// tracked.
func (s *DefaultService) shippedWithoutPicks(ctx context.Context, scope tenant.ResolvedScope, invoiceID string) (map[types.StockKey]bool, error) {
	if invoiceID == "" {
		return nil, nil
	}
	moves, err := s.invoiceMovements(ctx, scope, invoiceStockReference, invoiceID)
	if err != nil {
		return nil, err
	}
	delivered, err := billedDeliveredGoods(ctx, scope, ofInvoice, invoiceID)
	if err != nil {
		return nil, err
	}
	for _, g := range delivered {
		sent, err := s.invoiceMovements(ctx, scope, deliveryStockReference, g.deliveryID)
		if err != nil {
			return nil, err
		}
		for _, m := range sent {
			if conv.AsString(m["product_id"]) == g.productID && conv.AsString(m["product_variant_id"]) == g.variantID {
				moves = append(moves, m)
			}
		}
	}
	items, _, err := s.reversalItems(ctx, scope, moves, invoiceVoidStockReference, invoiceID, true)
	if err != nil {
		return nil, err
	}
	out := map[types.StockKey]bool{}
	named := map[types.StockKey]bool{}
	for _, item := range items {
		key := types.StockKey{ProductID: item.ProductID, VariantID: item.VariantID}
		named[key] = named[key] || len(item.SerialNumbers)+len(item.Batches) > 0
		out[key] = !named[key]
	}
	return out, nil
}

// sellSerialsToInvoice hands the lines' serials to the invoice's customer.
func (s *DefaultService) sellSerialsToInvoice(ctx context.Context, scope tenant.ResolvedScope, items []types.StockUpdateItem, invoiceID string) error {
	return s.moveInvoiceSerials(ctx, scope, items, func(sn string, row map[string]any, item types.StockUpdateItem) (map[string]any, error) {
		return map[string]any{"status": serialSold, "invoice_id": invoiceID, "warehouse_id": item.WarehouseID},
			checkSerialAvailable(sn, row, trackedMove{productID: item.ProductID, variantID: item.VariantID, warehouseID: item.WarehouseID})
	})
}

// takeSerialsBackFromInvoice makes the lines' serials available where they
// came back to. Only units still with the invoice's customer can come back.
func (s *DefaultService) takeSerialsBackFromInvoice(ctx context.Context, scope tenant.ResolvedScope, items []types.StockUpdateItem, invoiceID string) error {
	return s.moveInvoiceSerials(ctx, scope, items, func(sn string, row map[string]any, item types.StockUpdateItem) (map[string]any, error) {
		if row == nil || conv.AsString(row["product_id"]) != item.ProductID || serialState(row) != serialSold ||
			invoiceID == "" || conv.AsString(row["invoice_id"]) != invoiceID {
			return nil, apperr.Conflict("serial number " + sn + " is not recorded as sold on this invoice, so it cannot come back from it")
		}
		return map[string]any{"status": serialAvailable, "invoice_id": nil, "warehouse_id": item.WarehouseID}, nil
	})
}

// moveInvoiceSerials applies step to every serial of the lines, on rows locked
// in one order.
func (s *DefaultService) moveInvoiceSerials(
	ctx context.Context,
	scope tenant.ResolvedScope,
	items []types.StockUpdateItem,
	step func(string, map[string]any, types.StockUpdateItem) (map[string]any, error),
) error {
	var serials []string
	for _, item := range items {
		serials = append(serials, item.SerialNumbers...)
	}
	rows, err := s.lockSerials(ctx, scope, serials)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, item := range items {
		for _, sn := range item.SerialNumbers {
			row := rows[sn]
			patch, err := step(sn, row, item)
			if err != nil {
				return err
			}
			patch["updated_at"] = now
			if _, err := s.Repo().Update(ctx, "SerialNumber", conv.AsString(row["id"]), patch); err != nil {
				return fmt.Errorf("update serial number %s: %w", sn, err)
			}
		}
	}
	return nil
}

// reversalItems are the lines that undo recorded movements of a document, with
// the serials and batches those carried. A movement from before documents named
// them, or from before the product was tracked, gives back its quantity alone.
// reversed reports that voidReference already undid them.
func (s *DefaultService) reversalItems(
	ctx context.Context,
	scope tenant.ResolvedScope,
	moves []map[string]any,
	voidReference, documentID string,
	inbound bool,
) (items []types.StockUpdateItem, reversed bool, err error) {
	done, err := s.invoiceMovements(ctx, scope, voidReference, documentID)
	if err != nil {
		return nil, false, err
	}
	ids := make([]string, 0, len(moves))
	for _, m := range moves {
		ids = append(ids, conv.AsString(m["id"]))
	}
	batches, err := movementBatches(ctx, scope, ids)
	if err != nil {
		return nil, false, err
	}
	for _, m := range moves {
		item := restockItemFromMovement(m, inbound)
		item.Batches = batches[conv.AsString(m["id"])]
		items = append(items, item)
	}
	return items, len(done) > 0, nil
}

// movementBatches is what each movement carried of each batch, unsigned.
func movementBatches(ctx context.Context, scope tenant.ResolvedScope, movementIDs []string) (map[string][]plugincaps.StockBatch, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil || len(movementIDs) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT c.stock_movement_id, b.batch_number, ABS(c.quantity)::float8
		FROM stock_movement_batches c JOIN batches b ON b.id = c.batch_id
		WHERE c.tenant_id = $1::uuid AND c.company_id = $2 AND c.stock_movement_id = ANY($3)
		ORDER BY b.batch_number`, scope.TenantID, scope.CompanyID, movementIDs)
	if err != nil {
		return nil, fmt.Errorf("read the batches of stock movements: %w", err)
	}
	defer rows.Close()
	out := map[string][]plugincaps.StockBatch{}
	for rows.Next() {
		var id string
		var batch plugincaps.StockBatch
		if err := rows.Scan(&id, &batch.BatchNumber, &batch.Quantity); err != nil {
			return nil, fmt.Errorf("read the batches of stock movements: %w", err)
		}
		out[id] = append(out[id], batch)
	}
	return out, rows.Err()
}

// splitMovementSerials are the serials a movement lists (see CheckNewSerials).
func splitMovementSerials(listed any) []string {
	var out []string
	for sn := range strings.SplitSeq(conv.AsString(listed), ",") {
		if sn = strings.TrimSpace(sn); sn != "" {
			out = append(out, sn)
		}
	}
	return out
}
