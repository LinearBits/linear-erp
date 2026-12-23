package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Goods that come back but cannot be sold go in stock with their return or
// credit note, like the rest, and leave again by a stock adjustment: scrapped
// (its cost goes to inventory adjustments) or sent back to the supplier (its
// cost waits for the supplier's credit note). So the shelf count is right, and
// the loss is on the books as a loss and not as a sale's cost.

const stockAdjustmentReversalReference = "stock_adjustment_reversal"

// returnedLot is what one movement of the document put in one place: a batch
// of it, or its serial numbers, or untracked units.
type returnedLot struct {
	key       string
	warehouse string
	batch     string
	serials   []string
	left      float64
}

// takenLot is the part of a line one adjustment takes out.
type takenLot struct {
	warehouse string
	batch     string
	serials   []string
	quantity  float64
}

// TakeOutReturnedGoods posts the adjustments of a return's or credit note's
// goods that do not stay in stock, from where its movements put them.
func (s *DefaultService) TakeOutReturnedGoods(ctx context.Context, req plugincaps.ReturnedGoodsRequest) ([]plugincaps.ReturnedGoodsAdjustment, error) {
	if len(req.Lines) == 0 {
		return nil, nil
	}
	if strings.TrimSpace(req.DocumentID) == "" {
		return nil, apperr.Validation("the document the goods came back on is required")
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	var out []plugincaps.ReturnedGoodsAdjustment
	err = s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		lots, err := s.returnedLots(txCtx, scope, req.DocumentID)
		if err != nil {
			return err
		}
		for i, line := range req.Lines {
			if line.To != plugincaps.ReturnedGoodsScrapped && line.To != plugincaps.ReturnedGoodsToSupplier {
				return apperr.Validation("returned goods can be scrapped or sent back to the supplier")
			}
			goods, err := s.returnedGoodsParts(txCtx, scope, req.DocumentID, line, lots)
			if err != nil {
				return err
			}
			for _, item := range goods {
				taken, err := takeReturnedLots(lots, item)
				if err != nil {
					return err
				}
				for _, lot := range taken {
					posted, err := s.AdjustStock(txCtx, types.AdjustStockRequest{
						TenantID: scope.TenantID, CompanyID: scope.CompanyID,
						ProductID: item.ProductID, VariantID: item.VariantID, WarehouseID: lot.warehouse,
						AdjustmentType: line.To, Quantity: lot.quantity, Reason: req.Reason,
						SerialNumbers: lot.serials, BatchNumber: lot.batch,
						SourceType: req.DocumentType, SourceID: req.DocumentID,
					})
					if err != nil {
						return err
					}
					out = append(out, plugincaps.ReturnedGoodsAdjustment{
						Line: i, ID: posted.ID, Number: posted.Number, To: line.To, Quantity: lot.quantity,
						Pending: posted.Status == stockAdjustmentPendingApproval,
					})
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// returnedLots are what the document put in stock.
func (s *DefaultService) returnedLots(ctx context.Context, scope tenant.ResolvedScope, documentID string) ([]*returnedLot, error) {
	filters := pagination.SkipTotal(map[string]any{
		"tenant_id": scope.TenantID, "company_id": scope.CompanyID,
		"reference_id": documentID, "movement_type": "return_restock",
	})
	moves, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, err := s.Repo().List(ctx, "StockMovement", filters, limit, offset)
		return page, err
	})
	if err != nil {
		return nil, fmt.Errorf("list the returned goods: %w", err)
	}
	ids := make([]string, 0, len(moves))
	for _, m := range moves {
		ids = append(ids, conv.AsString(m["id"]))
	}
	batches, err := movementBatches(ctx, scope, ids)
	if err != nil {
		return nil, err
	}
	var lots []*returnedLot
	for _, m := range moves {
		lot := returnedLot{
			key:       bundleKey(conv.AsString(m["product_id"]), conv.AsString(m["product_variant_id"])),
			warehouse: conv.AsString(m["warehouse_id"]),
			serials:   splitMovementSerials(m["serial_number"]),
			left:      math.Abs(conv.ToFloat64(m["quantity"])),
		}
		for _, b := range batches[conv.AsString(m["id"])] {
			part := lot
			part.batch, part.left = b.BatchNumber, b.Quantity
			lots = append(lots, &part)
		}
		if len(batches[conv.AsString(m["id"])]) == 0 {
			lots = append(lots, &lot)
		}
	}
	return lots, nil
}

// returnedGoodsParts is the line itself, or the parts of the bundle it names
// as the document brought them back. A product the document put no stock in for
// (a service, a product stock is not kept of) has nothing to take out.
func (s *DefaultService) returnedGoodsParts(ctx context.Context, scope tenant.ResolvedScope, documentID string, line plugincaps.ReturnedGoodsLine, lots []*returnedLot) ([]plugincaps.ReturnedGoodsLine, error) {
	if !(line.Quantity > 0) || math.IsInf(line.Quantity, 0) {
		return nil, apperr.Validation("returned goods need a quantity greater than zero")
	}
	came := func(productID, variantID string) bool {
		key := bundleKey(productID, variantID)
		return slices.ContainsFunc(lots, func(l *returnedLot) bool { return l.key == key })
	}
	if came(line.ProductID, line.VariantID) {
		return []plugincaps.ReturnedGoodsLine{line}, nil
	}
	recorded, err := bundlesShippedBy(ctx, scope, invoiceStockDocCreditNote, documentID)
	if err != nil {
		return nil, err
	}
	parts, bundles, err := s.expandBundles(ctx, scope, []invoiceStockLine{{
		ProductID: line.ProductID, VariantID: line.VariantID, Quantity: line.Quantity,
	}}, recorded, true)
	if err != nil || len(bundles) == 0 {
		return nil, err
	}
	var out []plugincaps.ReturnedGoodsLine
	for _, part := range parts {
		if came(part.ProductID, part.VariantID) {
			out = append(out, plugincaps.ReturnedGoodsLine{
				ProductID: part.ProductID, VariantID: part.VariantID, Quantity: part.Quantity, To: line.To,
			})
		}
	}
	return out, nil
}

// takeReturnedLots takes a line's units out of the lots: the serial numbers or
// batches it names, else what is left in the order it came in.
func takeReturnedLots(lots []*returnedLot, line plugincaps.ReturnedGoodsLine) ([]takenLot, error) {
	key := bundleKey(line.ProductID, line.VariantID)
	var out []takenLot
	take := func(lot *returnedLot, quantity float64, serial string) {
		lot.left = money.Round(lot.left-quantity, money.MaxDecimals)
		at := slices.IndexFunc(out, func(t takenLot) bool { return t.warehouse == lot.warehouse && t.batch == lot.batch })
		if at < 0 {
			at = len(out)
			out = append(out, takenLot{warehouse: lot.warehouse, batch: lot.batch})
		}
		out[at].quantity = money.Round(out[at].quantity+quantity, money.MaxDecimals)
		if serial != "" {
			lot.serials = orderbilling.SerialsWithout(lot.serials, []string{serial})
			out[at].serials = append(out[at].serials, serial)
		}
	}
	fill := func(need float64, fits func(*returnedLot) bool) float64 {
		for _, lot := range lots {
			if lot.key != key || !fits(lot) {
				continue
			}
			if part := math.Min(need, lot.left); part > trackingEpsilon {
				take(lot, part, "")
				need = money.Round(need-part, money.MaxDecimals)
			}
		}
		return need
	}
	switch {
	case len(line.SerialNumbers) > 0:
		if math.Abs(float64(len(line.SerialNumbers))-line.Quantity) > trackingEpsilon {
			return nil, apperr.Validation("name one serial number for each unit taken out")
		}
		for _, sn := range line.SerialNumbers {
			at := slices.IndexFunc(lots, func(l *returnedLot) bool { return l.key == key && slices.Contains(l.serials, sn) })
			if at < 0 {
				return nil, apperr.Validation("serial number " + sn + " did not come back on this return")
			}
			take(lots[at], 1, sn)
		}
	case len(line.Batches) > 0:
		named := 0.0
		for _, b := range line.Batches {
			named += b.Quantity
			if fill(b.Quantity, func(l *returnedLot) bool { return l.batch == b.BatchNumber }) > trackingEpsilon {
				return nil, apperr.Validation(fmt.Sprintf("less than %s of batch %s came back on this return", orderbilling.FormatQuantity(b.Quantity), b.BatchNumber))
			}
		}
		if math.Abs(named-line.Quantity) > trackingEpsilon {
			return nil, apperr.Validation("the batches taken out must add up to the quantity")
		}
	default:
		if slices.ContainsFunc(lots, func(l *returnedLot) bool { return l.key == key && len(l.serials) > 0 }) {
			return nil, apperr.Validation("choose the serial numbers taken out")
		}
		if fill(line.Quantity, func(*returnedLot) bool { return true }) > trackingEpsilon {
			return nil, apperr.Validation(fmt.Sprintf("less than %s came back in stock on this return", orderbilling.FormatQuantity(line.Quantity)))
		}
	}
	return out, nil
}

// putBackReturnedGoods undoes what TakeOutReturnedGoods took out of the goods
// of a document that is voided: the void takes them all out again, as sold.
func (s *DefaultService) putBackReturnedGoods(ctx context.Context, scope tenant.ResolvedScope, documentID, because string) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT id, adjustment_number, adjustment_type, status, COALESCE(notes, '')
		FROM stock_adjustments
		WHERE tenant_id = $1::uuid AND company_id = $2 AND source_id = $3 AND status <> 'cancelled' AND deleted_at IS NULL
		ORDER BY id FOR UPDATE`, scope.TenantID, scope.CompanyID, documentID)
	if err != nil {
		return fmt.Errorf("read what the returned goods were taken out by: %w", err)
	}
	type adjustment struct{ ID, Number, Type, Status, Notes string }
	posted, err := pgx.CollectRows(rows, pgx.RowToStructByPos[adjustment])
	if err != nil {
		return fmt.Errorf("read what the returned goods were taken out by: %w", err)
	}
	for _, a := range posted {
		if a.Status != stockAdjustmentPosted {
			return apperr.Conflict("Stock adjustment " + a.Number + " of the returned goods waits for approval. Approve or reject it first, then try again.")
		}
		moves, err := s.invoiceMovements(ctx, scope, "stock_adjustment", a.ID)
		if err != nil {
			return err
		}
		items, _, err := s.reversalItems(ctx, scope, moves, stockAdjustmentReversalReference, a.ID, true)
		if err != nil {
			return err
		}
		if _, err := s.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
			TenantID: scope.TenantID, CompanyID: scope.CompanyID, Items: items,
			MovementType: "adjustment", ReferenceType: stockAdjustmentReversalReference, ReferenceID: a.ID,
			ReferenceNumber: a.Number, Reason: "Put back: " + because,
		}); err != nil {
			return err
		}
		for _, item := range items {
			if len(item.SerialNumbers) == 0 {
				continue
			}
			if err := s.adjustSerials(ctx, scope, trackedMove{
				productID: item.ProductID, variantID: item.VariantID, warehouseID: item.WarehouseID,
				delta: item.QuantityChange, serials: item.SerialNumbers,
			}, "Put back: "+because, time.Now()); err != nil {
				return err
			}
		}
		if err := s.postStockAdjustmentJournal(ctx, scope, "stock-adjustment-reversal:"+a.ID, "stock_adjustment", a.ID,
			adjustmentCounterAccount(a.Type), "Stock adjustment "+a.Number+" put back, "+because, items, nil); err != nil {
			return err
		}
		if _, err := s.deps.CRUD.Update(ctx, "StockAdjustment", a.ID, map[string]any{
			"status": stockAdjustmentCancelled, "notes": strings.TrimSpace(a.Notes + "\nPut back: " + because), "updated_at": time.Now(),
		}); err != nil {
			return fmt.Errorf("cancel stock adjustment %s: %w", a.Number, err)
		}
	}
	return nil
}
