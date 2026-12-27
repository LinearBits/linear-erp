package receiving

import (
	"context"
	"math"
	"strings"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/itemunits"
)

// QuickReceive receives goods from a supplier without a purchase order, in
// one transaction: the goods receipt, the stock at the line costs with its
// journal (Dr inventory / Cr goods received not invoiced, as any goods
// receipt), and the supplier's bill as a draft for accounts payable to check
// and issue. A retry with the same receipt_id receives nothing twice.
func (r *receiver) QuickReceive(ctx context.Context, req receivingtypes.QuickReceiveRequest) (receivingtypes.QuickReceiveResult, error) {
	var out receivingtypes.QuickReceiveResult
	scope, err := scopeFrom(ctx)
	if err != nil {
		return out, err
	}
	req.ReceiptID = strings.TrimSpace(req.ReceiptID)
	req.SupplierID = strings.TrimSpace(req.SupplierID)
	req.WarehouseID = strings.TrimSpace(req.WarehouseID)
	req.RegisterID = strings.TrimSpace(req.RegisterID)
	switch {
	case req.ReceiptID == "":
		return out, apperr.Validation("receipt_id is required")
	case req.SupplierID == "":
		return out, apperr.Validation("choose the supplier the goods came from")
	case len(req.Lines) == 0:
		return out, apperr.Validation("add at least one received line")
	}
	receivedAt, err := receiptDate(req.ReceivedDate, companyday.Location(ctx, r.crud, scope.CompanyID))
	if err != nil {
		return out, err
	}
	for i := range req.Lines {
		l := &req.Lines[i]
		l.ProductID = strings.TrimSpace(l.ProductID)
		l.VariantID = strings.TrimSpace(l.VariantID)
		if err := r.unpackLine(ctx, i, itemunits.Item{ProductID: l.ProductID, VariantID: l.VariantID}, &l.InPacks, &l.Quantity); err != nil {
			return out, err
		}
		packed := l.PackQuantity > 0
		if packed {
			if err := costPack(l); err != nil {
				return out, err
			}
		}
		if l.ProductID == "" || !validStockQuantity(l.Quantity) || !(l.UnitCost >= 0) || math.IsInf(l.UnitCost, 0) {
			return out, apperr.Validation("each line needs a product, a positive quantity with at most four decimal places and a unit cost of zero or more")
		}
		if !packed && !validate.NumericFitsScale(l.UnitCost, 10, 4) {
			return out, apperr.Validation("unit cost supports at most four decimal places and must fit the supported range")
		}
		l.Quantity = money.Round(l.Quantity, money.MaxDecimals)
		if !packed {
			l.UnitCost = money.Round(l.UnitCost, money.MaxDecimals)
		}
		if !validStockQuantity(l.Quantity) || !validate.NumericFitsScale(money.Round(l.UnitCost, money.MaxDecimals), 10, 4) {
			return out, apperr.Validation("receipt line exceeds the supported range")
		}
	}
	if r.receipts == nil {
		return out, apperr.ServiceUnavailable("goods receipt persistence is unavailable")
	}

	err = r.receipts.InTx(ctx, func(txCtx context.Context) error {
		rules, err := r.purchasingRules(txCtx, scope)
		if err != nil {
			return err
		}
		head, err := r.receipts.PrepareQuickReceipt(txCtx, scope, req, receivedAt, func(ctx context.Context) (string, error) {
			return r.defaultReceivingWarehouse(ctx, scope, "", rules)
		})
		if err != nil {
			return err
		}
		posted, number, previousLines, err := r.receipts.BeginReceipt(txCtx, scope, head.receiptHead)
		if err != nil {
			return err
		}
		head.Number = number
		head.NoBill = !rules.AutoBillOnReceipt
		lines := make([]receiptLine, 0, len(req.Lines))
		for _, l := range req.Lines {
			line := receiptLine{
				ProductID: l.ProductID, VariantID: l.VariantID, ProductName: strings.TrimSpace(l.ProductName),
				WarehouseID: head.WarehouseID, Quantity: l.Quantity, UnitCost: l.UnitCost, InPacks: l.InPacks, Tracking: l.Tracking,
			}
			if l.PackQuantity > 0 {
				line.PackCost = &l.PackCost
			}
			lines = append(lines, line)
		}
		out = receivingtypes.QuickReceiveResult{
			ReceiptID:       req.ReceiptID,
			ReceiptNumber:   head.Number,
			BillID:          headBillID(head.receiptHead),
			AlreadyReceived: posted,
		}
		if posted {
			if !receiptLinesMatch(len(lines), previousLines, func(i int, previous receiptLine) bool {
				line := lines[i]
				return line.ProductID == previous.ProductID && line.VariantID == previous.VariantID &&
					line.WarehouseID == previous.WarehouseID &&
					validStockQuantity(previous.Quantity) && line.Quantity == money.Round(previous.Quantity, money.MaxDecimals) &&
					(samePacks(line, previous) || line.PackCost == nil && previous.PackCost == nil &&
						validate.NumericFitsScale(previous.UnitCost, 10, 4) && line.UnitCost == money.Round(previous.UnitCost, money.MaxDecimals)) &&
					sameReceiptTracking(line.Tracking, previous.Tracking)
			}) {
				return apperr.Conflict("receipt_id is already used with different lines")
			}
			if head.PostedTotal != nil {
				if *head.PostedTotal < 0 || math.IsNaN(*head.PostedTotal) || math.IsInf(*head.PostedTotal, 0) {
					return apperr.Conflict("posted receipt has an invalid total")
				}
				out.Total = *head.PostedTotal
			} else {
				decimals, err := r.currencyDecimals(txCtx, scope, head.Currency)
				if err != nil {
					return err
				}
				if out.Total, err = receiptDocumentTotal(previousLines, decimals); err != nil {
					return err
				}
			}
			out.BillID, err = r.receipts.PostedReceiptBillID(txCtx, scope, req.ReceiptID)
			return err
		}
		decimals, err := r.currencyDecimals(txCtx, scope, head.Currency)
		if err != nil {
			return err
		}
		bill := receiptBill(head.receiptHead, lines, decimals, req.Reference, req.Notes)
		out.Total = bill.Total
		if err := r.recordTracking(txCtx, scope, head.receiptHead, lines); err != nil {
			return err
		}
		// The lines are costed in base currency: no conversion.
		if err := r.postStockAndJournal(txCtx, scope, req.ReceiptID, head.Number, lines, "", receivedAt); err != nil {
			return err
		}
		if err := r.receipts.MarkReceived(txCtx, scope, req.ReceiptID, lines); err != nil {
			return err
		}
		if !head.NoBill {
			if err := r.receipts.CreateDraftBill(txCtx, scope, bill); err != nil {
				return err
			}
		}
		return r.publishReceiptPosted(txCtx, head.receiptHead, out.Total, "", "", nil)
	})
	if err != nil {
		return receivingtypes.QuickReceiveResult{}, err
	}
	return out, nil
}
