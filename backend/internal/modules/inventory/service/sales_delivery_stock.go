package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Stock references of a sales delivery: the goods it sent, and their return
// when it is cancelled.
const (
	deliveryStockReference       = "sales_delivery"
	deliveryReturnStockReference = "sales_delivery_return"
)

// ShipSalesDelivery takes a delivery's stocked lines, and the parts of its
// bundles, out of its warehouse in the caller's transaction
// (plugincaps.SalesOrderStockPort): at average cost,
// under the product's negative-stock rule, using what the order set aside. It
// posts Dr goods delivered, not invoiced / Cr inventory: the sale's revenue is
// booked by its invoice, which moves the cost to cost of goods sold in the
// same way (IssueInvoiceStock). A retry finds the goods gone and moves nothing.
func (s *DefaultService) ShipSalesDelivery(ctx context.Context, delivery, order map[string]any) error {
	deliveryID, scope, err := deliveryScope(ctx, delivery)
	if err != nil {
		return err
	}
	number := conv.AsString(delivery["delivery_number"])
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := lockDeliveredGoods(txCtx, scope, deliveryID); err != nil {
			return err
		}
		sent, err := s.invoiceMovements(txCtx, scope, deliveryStockReference, deliveryID)
		if err != nil || len(sent) > 0 {
			return err
		}
		parsed, err := decodeInvoiceItems(delivery["items"])
		if err != nil {
			return err
		}
		lines, err := stockLinesFromItems(parsed, strings.TrimSpace(conv.AsString(delivery["warehouse_id"])))
		if err != nil {
			return err
		}
		kept, err := s.setAsideBundles(txCtx, scope, conv.AsString(order["id"]))
		if err != nil {
			return err
		}
		lines, bundles, err := s.expandBundles(txCtx, scope, lines, kept, false)
		if err != nil {
			return err
		}
		if lines, err = s.stockedInvoiceLines(txCtx, scope.CompanyID, lines, false); err != nil || len(lines) == 0 {
			return err
		}
		items, err := s.invoiceStockItems(txCtx, scope, lines, -1)
		if err != nil {
			return err
		}
		if len(bundles) > 0 {
			if err := s.pickBundledBatches(txCtx, lines, items); err != nil {
				return err
			}
			if err := claimInvoiceStockDocument(txCtx, scope, invoiceStockDocDelivery, deliveryID); err != nil {
				return err
			}
			if err := recordShippedBundles(txCtx, scope, invoiceStockDocDelivery, deliveryID, bundles); err != nil {
				return err
			}
		}
		if err := s.checkDocumentPicks(txCtx, items, nil); err != nil {
			return err
		}
		for i := range items {
			items[i].ReservationRef = conv.AsString(order["id"])
		}
		if err := s.lockOrderGoods(txCtx, scope, conv.AsString(order["id"]), items); err != nil {
			return err
		}
		if _, err := s.AtomicStockUpdate(txCtx, types.AtomicStockUpdateRequest{
			TenantID: scope.TenantID, CompanyID: scope.CompanyID, Items: items,
			MovementType: "sale", ReferenceType: deliveryStockReference, ReferenceID: deliveryID,
			ReferenceNumber: number, Reason: "Delivery " + number,
		}); err != nil {
			return err
		}
		if err := s.moveInvoiceSerials(txCtx, scope, items, func(sn string, row map[string]any, item types.StockUpdateItem) (map[string]any, error) {
			return map[string]any{"status": serialSold, "delivery_id": deliveryID, "invoice_id": nil, "warehouse_id": item.WarehouseID},
				checkSerialAvailable(sn, row, trackedMove{productID: item.ProductID, variantID: item.VariantID, warehouseID: item.WarehouseID})
		}); err != nil {
			return err
		}
		if err := s.trimSalesOrderHolds(txCtx, scope, order); err != nil {
			return err
		}
		if sent, err = s.invoiceMovements(txCtx, scope, deliveryStockReference, deliveryID); err != nil {
			return err
		}
		return s.postDeliveredGoods(txCtx, scope, delivery, sent, false)
	})
}

// ReturnSalesDelivery puts back what ShipSalesDelivery took out, at the cost
// it left at, and reverses its journal (plugincaps.SalesOrderStockPort). A
// retry finds the return recorded.
func (s *DefaultService) ReturnSalesDelivery(ctx context.Context, delivery map[string]any) error {
	deliveryID, scope, err := deliveryScope(ctx, delivery)
	if err != nil {
		return err
	}
	number := conv.AsString(delivery["delivery_number"])
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if err := lockDeliveredGoods(txCtx, scope, deliveryID); err != nil {
			return err
		}
		sent, err := s.invoiceMovements(txCtx, scope, deliveryStockReference, deliveryID)
		if err != nil || len(sent) == 0 {
			return err
		}
		items, returned, err := s.reversalItems(txCtx, scope, sent, deliveryReturnStockReference, deliveryID, true)
		if err != nil || returned {
			return err
		}
		if billed, err := billedDeliveredGoods(txCtx, scope, ofDelivery, deliveryID); err != nil {
			return err
		} else if len(billed) > 0 {
			return apperr.Conflict("an invoice bills the goods of delivery " + number + "; void that invoice before cancelling the delivery")
		}
		if _, err := s.AtomicStockUpdate(txCtx, types.AtomicStockUpdateRequest{
			TenantID: scope.TenantID, CompanyID: scope.CompanyID, Items: items,
			MovementType: "void_reversal", ReferenceType: deliveryReturnStockReference, ReferenceID: deliveryID,
			ReferenceNumber: number, Reason: "Cancelled delivery " + number,
		}); err != nil {
			return err
		}
		if err := s.moveInvoiceSerials(txCtx, scope, items, func(sn string, row map[string]any, item types.StockUpdateItem) (map[string]any, error) {
			if err := checkSerialDelivered(sn, row, item.ProductID, deliveryID, ""); err != nil {
				return nil, err
			}
			return map[string]any{"status": serialAvailable, "delivery_id": nil, "warehouse_id": item.WarehouseID}, nil
		}); err != nil {
			return err
		}
		return s.postDeliveredGoods(txCtx, scope, delivery, sent, true)
	})
}

func deliveryScope(ctx context.Context, delivery map[string]any) (string, tenant.ResolvedScope, error) {
	id := strings.TrimSpace(conv.AsString(delivery["id"]))
	if id == "" {
		return "", tenant.ResolvedScope{}, apperr.Validation("delivery id is required")
	}
	scope, err := tenant.ResolveScope(ctx, conv.AsString(delivery["tenant_id"]), conv.AsString(delivery["company_id"]))
	return id, scope, err
}

// checkSerialDelivered: the unit is with the customer from this delivery, and
// on this invoice ("" for none).
func checkSerialDelivered(sn string, row map[string]any, productID, deliveryID, invoiceID string) error {
	if row == nil || conv.AsString(row["product_id"]) != productID || serialState(row) != serialSold ||
		conv.AsString(row["delivery_id"]) != deliveryID || conv.AsString(row["invoice_id"]) != invoiceID {
		return apperr.Conflict("serial number " + sn + " is not recorded as sent on this delivery")
	}
	return nil
}

// postDeliveredGoods books what a delivery's goods cost: Dr goods delivered,
// not invoiced / Cr the products' inventory accounts, or the reverse when it
// is cancelled. Each product is rounded on its own, so the invoices that bill
// it clear exactly what was booked (deliveredUnits).
func (s *DefaultService) postDeliveredGoods(ctx context.Context, scope tenant.ResolvedScope, delivery map[string]any, moves []map[string]any, reverse bool) error {
	if s.finance == nil {
		return nil
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, s.deps.CRUD, scope.CompanyID)
	if err != nil {
		return err
	}
	var values []plugincaps.ProductValue
	var ids []string
	total := 0.0
	for _, m := range moves {
		value := movementValue(m, decimals)
		if value <= 0 {
			continue
		}
		product := conv.AsString(m["product_id"])
		values, ids = append(values, plugincaps.ProductValue{ProductID: product, Value: value}), append(ids, product)
		total = money.Round(total+value, decimals)
	}
	if total <= 0 {
		return nil
	}
	accounts, err := plugincaps.InventoryAccounts(ctx, s.deps.CRUD, scope.TenantID, scope.CompanyID, ids)
	if err != nil {
		return fmt.Errorf("classify delivered products: %w", err)
	}
	deliveryID, number := conv.AsString(delivery["id"]), conv.AsString(delivery["delivery_number"])
	desc, key := "Goods delivered, delivery "+number, "delivery-goods:"+deliveryID
	if reverse {
		desc, key = "Goods delivered reversed, cancelled delivery "+number, "delivery-goods-return:"+deliveryID
	}
	lines := plugincaps.InventoryJournalLines(values, accounts, total, decimals, reverse, desc)
	sent := plugincaps.JournalLine{AccountID: plugincaps.GoodsDeliveredNotInvoicedAccount, Description: desc}
	if reverse {
		sent.Credit = total
		lines = append(lines, sent)
	} else {
		sent.Debit = total
		lines = append([]plugincaps.JournalLine{sent}, lines...)
	}
	_, err = plugincaps.PostJournalSideEffect(ctx, s.finance, plugincaps.JournalSideEffectConfig{
		CompanyID: scope.CompanyID, Description: desc, DedupeKey: key,
		ReferenceType: deliveryStockReference, ReferenceID: deliveryID, ReferenceNumber: number,
		Date: time.Time{}, Lines: lines,
		CostSource: plugincaps.CostSource{WarehouseID: conv.AsString(delivery["warehouse_id"])},
	})
	return err
}

// movementValue is what a movement's goods cost, rounded to the currency.
func movementValue(m map[string]any, decimals int) float64 {
	return money.Round(math.Abs(conv.ToFloat64(m["quantity"]))*math.Abs(conv.ToFloat64(m["unit_cost"])), decimals)
}
