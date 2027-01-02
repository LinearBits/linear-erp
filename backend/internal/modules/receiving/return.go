package receiving

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// supplierReturnMovementType is the stock movement type of goods sent back
// to their supplier.
const supplierReturnMovementType = "supplier_return"

// inventoryAdjustmentAccount takes the difference between what the receipt
// accrued for returned goods and their current average cost.
const inventoryAdjustmentAccount = "inventory_adjustment"

// creditNoteID is the id of the draft supplier credit note a return raises.
func creditNoteID(returnID string) string { return "credit-" + returnID }

// returnDate parses an optional YYYY-MM-DD date as that day in the company's
// time zone (now when empty); goods cannot leave in the future or before
// the day they came in.
func returnDate(raw string, loc *time.Location, receivedAt time.Time) (time.Time, error) {
	d := strings.TrimSpace(raw)
	if loc == nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	day := now
	if d != "" {
		parsed, err := time.ParseInLocation(time.DateOnly, d, loc)
		if err != nil {
			return time.Time{}, apperr.Validation("returned_date must be a date (YYYY-MM-DD)")
		}
		if parsed.After(now) {
			return time.Time{}, apperr.Validation("returned_date cannot be in the future")
		}
		day = parsed
	}
	if !receivedAt.IsZero() && day.In(loc).Format(time.DateOnly) < receivedAt.In(loc).Format(time.DateOnly) {
		return time.Time{}, apperr.Validation("goods cannot go back before the day they were received")
	}
	return day, nil
}

// ReturnToSupplier sends goods of a posted receipt back to its supplier (see
// ReturnToSupplierRequest). A retry with the same return_id returns what the
// first call did.
func (r *receiver) ReturnToSupplier(ctx context.Context, req receivingtypes.ReturnToSupplierRequest) (receivingtypes.ReturnToSupplierResult, error) {
	var out receivingtypes.ReturnToSupplierResult
	scope, err := scopeFrom(ctx)
	if err != nil {
		return out, err
	}
	req.ReceiptID, req.ReturnID, req.Reason = strings.TrimSpace(req.ReceiptID), strings.TrimSpace(req.ReturnID), strings.TrimSpace(req.Reason)
	switch {
	case req.ReceiptID == "":
		return out, apperr.Validation("receipt_id is required")
	case req.ReturnID == "":
		return out, apperr.Validation("return_id is required")
	case len(req.Lines) == 0:
		return out, apperr.Validation("add at least one returned line")
	}
	if r.receipts == nil {
		return out, apperr.ServiceUnavailable("goods receipt persistence is unavailable")
	}
	loc := companyday.Location(ctx, r.crud, scope.CompanyID)
	err = r.receipts.InTx(ctx, func(txCtx context.Context) error {
		// The order is locked before the receipt, as receiving does.
		orderID, err := r.receipts.ReceiptOrderID(txCtx, scope, req.ReceiptID)
		if err != nil {
			return err
		}
		var po purchaseOrderHead
		if orderID != "" {
			if po, _, err = r.receipts.LockPurchaseOrder(txCtx, scope, orderID); err != nil {
				return err
			}
		}
		rec, err := r.receipts.LockReceipt(txCtx, scope, req.ReceiptID)
		if err != nil {
			return err
		}
		out = receivingtypes.ReturnToSupplierResult{
			ReturnID: req.ReturnID, ReceiptID: rec.ID, ReceiptNumber: rec.Number,
			PurchaseOrderID: rec.PurchaseOrderID, PurchaseOrderStatus: po.Status,
		}
		for _, prev := range rec.Returns {
			if prev.ID != req.ReturnID {
				continue
			}
			if prev.Replace != req.Replace || !sameReturnLines(prev.Lines, req.Lines, rec.Lines) {
				return apperr.Conflict("return_id is already used with different lines")
			}
			out.Value, out.BillID, out.CreditNoteID = prev.Value, prev.BillID, prev.CreditNoteID
			out.PurchaseOrderStatus = firstNonBlank(prev.OrderStatus, po.Status)
			out.AlreadyReturned = true
			return nil
		}
		// The return's journal is posted once per return_id in the company:
		// the same id on another receipt would move its stock and bill but
		// post no journal.
		if other, err := r.receipts.ReturnReceipt(txCtx, scope, req.ReturnID, rec.ID); err != nil {
			return err
		} else if other != "" {
			return apperr.Conflict("return_id is already used by goods receipt " + other)
		}
		if rec.Status != "received" {
			return apperr.Conflict("goods receipt " + firstNonBlank(rec.Number, rec.ID) + " is " + firstNonBlank(rec.Status, "not posted") + "; only posted goods can be returned")
		}
		returnedAt, err := returnDate(req.ReturnedDate, loc, rec.ReceivedAt)
		if err != nil {
			return err
		}
		if req.Replace {
			if rec.PurchaseOrderID == "" {
				return apperr.Validation("only goods received against a purchase order can be sent back for replacement")
			}
			switch po.Status {
			case "partially_received", "received":
			default:
				return apperr.Conflict("purchase order " + po.OrderNumber + " is " + po.Status + "; it cannot expect the goods again")
			}
		}
		picks, err := pickReturnLines(req.Lines, rec.Lines)
		if err != nil {
			return err
		}
		if moves := returnTrackingMoves(rec, picks); len(moves) > 0 {
			if err := r.receipts.ReturnTracking(txCtx, scope, req.ReturnID, moves); err != nil {
				return err
			}
		}
		decimals, err := plugincaps.CompanyDecimals(txCtx, r.crud, scope.CompanyID)
		if err != nil {
			return err
		}
		rate, err := r.baseCurrencyRate(txCtx, scope, rec.ID, rec.Currency, rec.ReceivedAt)
		if err != nil {
			return err
		}
		lines := slices.Clone(rec.Lines)
		var total float64
		for i := range picks {
			line := &lines[picks[i].Line]
			// What the receipt accrued for the line, as it was posted; the
			// last units back take what is left of it, so a line returned in
			// parts clears exactly its accrual.
			accrued := money.Round(line.amount()*rate, decimals)
			if money.Round(line.ReturnedQuantity+picks[i].Quantity, money.MaxDecimals) >= money.Round(line.Quantity, money.MaxDecimals) {
				picks[i].Value = money.Round(accrued-line.ReturnedValue, decimals)
			} else {
				picks[i].Value = money.Round(accrued*picks[i].Quantity/line.Quantity, decimals)
			}
			line.ReturnedQuantity = money.Round(line.ReturnedQuantity+picks[i].Quantity, money.MaxDecimals)
			line.ReturnedValue = money.Round(line.ReturnedValue+picks[i].Value, decimals)
			total += picks[i].Value
		}
		total = money.Round(total, decimals)
		out.Value = total
		if err := r.postReturnStockAndJournal(txCtx, scope, req.ReturnID, rec, lines, picks, total, decimals, returnedAt); err != nil {
			return err
		}
		if req.Replace {
			returned := map[string]float64{}
			for _, p := range picks {
				lineID := lines[p.Line].PurchaseOrderLineID
				if lineID == "" {
					return apperr.Conflict("goods receipt line " + fmt.Sprint(p.Line+1) + " names no purchase order line")
				}
				returned[lineID] = money.Round(returned[lineID]+p.Quantity, money.MaxDecimals)
			}
			if out.PurchaseOrderStatus, err = r.receipts.ReturnPurchaseOrderReceipt(txCtx, scope, rec.PurchaseOrderID, returned); err != nil {
				return err
			}
		}
		if out.BillID, out.CreditNoteID, err = r.settleReturnBill(txCtx, scope, req, rec, picks, total, returnedAt); err != nil {
			return err
		}
		ret := supplierReturn{
			ID: req.ReturnID, Date: returnedAt.Format(time.DateOnly), Value: total, Replace: req.Replace,
			Reason: req.Reason, BillID: out.BillID, CreditNoteID: out.CreditNoteID,
			OrderStatus: out.PurchaseOrderStatus, Lines: picks,
		}
		if err := r.recordReturn(txCtx, scope, rec.ID, lines, ret); err != nil {
			return err
		}
		return r.publishOrderStatus(txCtx, rec.PurchaseOrderID, po.Status, out.PurchaseOrderStatus, map[string]any{
			"order_number": po.OrderNumber, "supplier_id": po.SupplierID, "supplier_name": po.SupplierName,
			"goods_receipt_id": rec.ID, "supplier_return_id": ret.ID,
		})
	})
	if err != nil {
		return receivingtypes.ReturnToSupplierResult{}, err
	}
	return out, nil
}

// pickReturnLines finds the receipt line of each returned line and checks
// what it still holds (received less returned) and its serials.
func pickReturnLines(requested []receivingtypes.ReturnToSupplierLine, lines []receiptLine) ([]returnedLine, error) {
	left := make([]float64, len(lines))
	for i, l := range lines {
		left[i] = money.Round(l.Quantity-l.ReturnedQuantity, money.MaxDecimals)
	}
	out := make([]returnedLine, 0, len(requested))
	for i, req := range requested {
		qty := money.Round(req.Quantity, money.MaxDecimals)
		if !validStockQuantity(req.Quantity) || qty <= 0 {
			return nil, apperr.Validation(fmt.Sprintf("line %d: the returned quantity must be greater than zero, with at most four decimal places", i+1))
		}
		lineID, productID, variantID := strings.TrimSpace(req.PurchaseOrderLineID), strings.TrimSpace(req.ProductID), strings.TrimSpace(req.VariantID)
		if lineID == "" && productID == "" {
			return nil, apperr.Validation(fmt.Sprintf("line %d: name the po_line_id or product_id returned", i+1))
		}
		names := func(l receiptLine) bool {
			return (lineID == "" || l.PurchaseOrderLineID == lineID) && (productID == "" || l.ProductID == productID) &&
				(variantID == "" || l.VariantID == variantID)
		}
		idx := -1
		if req.Line != nil {
			j := *req.Line
			if j < 0 || j >= len(lines) || !names(lines[j]) {
				return nil, apperr.Validation(fmt.Sprintf("line %d: receipt line %d is not the order line or product named", i+1, j+1))
			}
			if left[j] < qty {
				return nil, apperr.Validation(fmt.Sprintf("line %d: receipt line %d has only %s still held to send back", i+1, j+1, formatQuantity(left[j])))
			}
			idx = j
		}
		for j, l := range lines {
			if idx >= 0 {
				break
			}
			if !names(l) || (lineID == "" && variantID == "" && l.VariantID != "") || !holdsSerials(l, req.SerialNumbers) {
				continue
			}
			if left[j] >= qty {
				idx = j
			}
		}
		if idx < 0 {
			return nil, apperr.Validation(fmt.Sprintf("line %d: the receipt has no line with %s still held to send back", i+1, formatQuantity(qty)))
		}
		serials, err := returnedSerials(req.SerialNumbers, lines[idx], qty, i+1)
		if err != nil {
			return nil, err
		}
		left[idx] = money.Round(left[idx]-qty, money.MaxDecimals)
		out = append(out, returnedLine{Line: idx, Quantity: qty, SerialNumbers: serials})
	}
	return out, nil
}

// holdsSerials says the receipt line brought in every named serial, so a
// return naming serials is taken from the line they came in on.
func holdsSerials(l receiptLine, serials []string) bool {
	for _, s := range serials {
		if s = strings.TrimSpace(s); s != "" && !slices.Contains(l.SerialNumbers, s) {
			return false
		}
	}
	return true
}

// returnedSerials checks a serial-tracked line sends back one received unit
// per quantity; other lines send none.
func returnedSerials(raw []string, line receiptLine, qty float64, n int) ([]string, error) {
	serials := make([]string, 0, len(raw))
	for _, s := range raw {
		if s = strings.TrimSpace(s); s != "" {
			serials = append(serials, s)
		}
	}
	if len(line.SerialNumbers) == 0 {
		if len(serials) > 0 {
			return nil, apperr.Validation(fmt.Sprintf("line %d: the receipt line has no serial numbers", n))
		}
		return nil, nil
	}
	if float64(len(serials)) != qty {
		return nil, apperr.Validation(fmt.Sprintf("line %d: name one received serial number per unit sent back", n))
	}
	seen := map[string]bool{}
	for _, s := range serials {
		if seen[s] || !slices.Contains(line.SerialNumbers, s) {
			return nil, apperr.Validation(fmt.Sprintf("line %d: serial %s was not received on this line or is repeated", n, s))
		}
		seen[s] = true
	}
	return serials, nil
}

func formatQuantity(q float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", q), "0"), ".")
}

// sameReturnLines says a retry asks for the return already posted.
func sameReturnLines(prev []returnedLine, requested []receivingtypes.ReturnToSupplierLine, lines []receiptLine) bool {
	if len(prev) != len(requested) {
		return false
	}
	for i, p := range prev {
		req := requested[i]
		if p.Line < 0 || p.Line >= len(lines) || money.Round(req.Quantity, money.MaxDecimals) != p.Quantity ||
			(req.Line != nil && *req.Line != p.Line) {
			return false
		}
		l := lines[p.Line]
		if (req.PurchaseOrderLineID != "" && strings.TrimSpace(req.PurchaseOrderLineID) != l.PurchaseOrderLineID) ||
			(req.ProductID != "" && strings.TrimSpace(req.ProductID) != l.ProductID) ||
			(strings.TrimSpace(req.VariantID) != "" && strings.TrimSpace(req.VariantID) != l.VariantID) {
			return false
		}
		if len(req.SerialNumbers) > 0 && !sameStringSlice(req.SerialNumbers, p.SerialNumbers) {
			return false
		}
	}
	return true
}

func sameStringSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	counts := make(map[string]int, len(a))
	for _, s := range a {
		counts[strings.TrimSpace(s)]++
	}
	for _, s := range b {
		k := strings.TrimSpace(s)
		if counts[k] == 0 {
			return false
		}
		counts[k]--
	}
	return true
}

// postReturnStockAndJournal takes the goods out of the warehouses they came
// into, at their current average cost, and posts Dr goods received not
// invoiced (what the receipt accrued for them) / Cr inventory, the difference
// to inventory adjustments, once per return.
func (r *receiver) postReturnStockAndJournal(ctx context.Context, scope receiptScope, returnID string, rec lockedReceipt, lines []receiptLine, picks []returnedLine, total float64, decimals int, returnedAt time.Time) error {
	type stockSource struct{ productID, variantID, warehouseID string }
	var items []plugincaps.StockItem
	index := map[stockSource]int{}
	var ids []string
	for _, p := range picks {
		l := lines[p.Line]
		key := stockSource{l.ProductID, l.VariantID, firstNonBlank(l.WarehouseID, rec.WarehouseID)}
		if i, ok := index[key]; ok {
			items[i].Delta = money.Round(items[i].Delta-p.Quantity, money.MaxDecimals)
			items[i].SerialNumbers = append(items[i].SerialNumbers, p.SerialNumbers...)
			items[i].Batches = append(items[i].Batches, l.batches(p.Quantity)...)
			continue
		}
		index[key] = len(items)
		if !slices.Contains(ids, l.ProductID) {
			ids = append(ids, l.ProductID)
		}
		items = append(items, plugincaps.StockItem{
			ProductID: l.ProductID, VariantID: l.VariantID, WarehouseID: key.warehouseID,
			Delta: -p.Quantity, MovementType: supplierReturnMovementType,
			ReferenceID: returnID, ReferenceNumber: rec.Number,
			SerialNumbers: slices.Clone(p.SerialNumbers), Batches: l.batches(p.Quantity),
		})
	}
	stock, err := r.inventory.AtomicStockUpdate(ctx, plugincaps.StockUpdateRequest{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, Items: items, MeasureValuation: true, MovedAt: returnedAt,
	})
	if err != nil {
		return err
	}
	accounts, err := plugincaps.InventoryAccounts(ctx, r.crud, scope.TenantID, scope.CompanyID, ids)
	if err != nil {
		return fmt.Errorf("classify returned products: %w", err)
	}
	journal := returnJournalLines(ids, stock.ValuationChanges, accounts, total, decimals)
	if len(journal) == 0 {
		return nil
	}
	_, err = plugincaps.PostJournalSideEffect(ctx, r.finance, plugincaps.JournalSideEffectConfig{
		CompanyID:     scope.CompanyID,
		Description:   "Goods returned to supplier from receipt " + firstNonBlank(rec.Number, rec.ID),
		DedupeKey:     plugincaps.GoodsReturnJournalKey(returnID),
		ReferenceType: "goods_return",
		ReferenceID:   returnID,
		Date:          returnedAt,
		Lines:         journal,
		CostSource:    stockCostSource(items),
	})
	return err
}

// returnJournalLines debits goods received not invoiced with what the receipt
// accrued for the returned goods, credits each inventory account with the
// value that left it and puts the difference in inventory adjustments.
func returnJournalLines(productIDs []string, valuationChanges map[string]float64, accounts map[string]string, accrued float64, decimals int) []plugincaps.JournalLine {
	const desc = "Goods returned to supplier"
	var out []plugincaps.JournalLine
	if accrued > 0 {
		out = append(out, plugincaps.JournalLine{AccountID: plugincaps.GoodsReceivedNotInvoicedAccount, Debit: accrued, Description: desc})
	}
	byAccount := map[string]float64{}
	var order []string
	var left float64
	for _, id := range productIDs {
		value := money.Round(-valuationChanges[id], decimals)
		if value <= 0 || math.IsNaN(value) {
			continue
		}
		account := firstNonBlank(accounts[id], plugincaps.InventoryAccount)
		if _, ok := byAccount[account]; !ok {
			order = append(order, account)
		}
		byAccount[account] += value
		left += value
	}
	for _, account := range order {
		out = append(out, plugincaps.JournalLine{AccountID: account, Credit: money.Round(byAccount[account], decimals), Description: desc})
	}
	switch diff := money.Round(accrued-money.Round(left, decimals), decimals); {
	case diff > 0:
		out = append(out, plugincaps.JournalLine{AccountID: inventoryAdjustmentAccount, Credit: diff, Description: desc + ": cost difference"})
	case diff < 0:
		out = append(out, plugincaps.JournalLine{AccountID: inventoryAdjustmentAccount, Debit: -diff, Description: desc + ": cost difference"})
	}
	return out
}

// settleReturnBill takes the returned goods off the receipt's draft bill, or
// raises a draft supplier credit note for them when that bill is issued. A
// cancelled or void bill, or none, is left alone.
func (r *receiver) settleReturnBill(ctx context.Context, scope receiptScope, req receivingtypes.ReturnToSupplierRequest, rec lockedReceipt, picks []returnedLine, value float64, returnedAt time.Time) (billID, creditID string, err error) {
	bill, found, err := r.receipts.ReceiptBill(ctx, scope, rec.ID)
	if err != nil || !found {
		return "", "", err
	}
	switch bill.Status {
	case "cancelled", "canceled", "voided", "void":
		return "", "", nil
	case "sent", "partially_paid", "paid", "overdue":
	case "draft", "":
		items, err := billWithoutReturned(bill.Items, rec.Lines, picks)
		if err != nil {
			return "", "", err
		}
		return bill.ID, "", r.receipts.UpdateDraftBillItems(ctx, bill.ID, items)
	default:
		return "", "", apperr.Conflict("the receipt's bill is " + bill.Status + "; decide it before sending goods back")
	}
	decimals, err := r.currencyDecimals(ctx, scope, firstNonBlank(bill.Currency, rec.Currency))
	if err != nil {
		return "", "", err
	}
	var items []map[string]any
	grossBillSub := 0.0
	for _, it := range bill.Items {
		grossBillSub += conv.ToFloat64(it["subtotal"])
	}
	for _, p := range picks {
		at := billItemFor(bill.Items, rec.Lines, p.Line)
		if at < 0 {
			return "", "", apperr.Conflict(fmt.Sprintf("the receipt's bill has no line for receipt line %d", p.Line+1))
		}
		billQty := conv.ToFloat64(bill.Items[at]["quantity"])
		lineSub := conv.ToFloat64(bill.Items[at]["subtotal"])
		unit, lineTotal := conv.ToFloat64(bill.Items[at]["unit_price"]), 0.0
		if billQty > 0 && lineSub > 0 {
			if bill.Subtotal > 0 && grossBillSub > 0 && bill.Subtotal < grossBillSub {
				lineSub = lineSub * (bill.Subtotal / grossBillSub)
			}
			unit = money.Round(lineSub/billQty, money.MaxDecimals)
			if p.Quantity == billQty {
				lineTotal = money.Round(lineSub, decimals)
			} else {
				lineTotal = money.Round(unit*p.Quantity, decimals)
			}
		} else {
			lineTotal = money.Round(unit*p.Quantity, decimals)
		}
		items = append(items, map[string]any{
			"product_id": rec.Lines[p.Line].ProductID, "variant_id": rec.Lines[p.Line].VariantID,
			"product_name": rec.Lines[p.Line].ProductName, "quantity": p.Quantity,
			"unit_price": unit, "discount": 0, "subtotal": lineTotal,
			"credited_invoice_line": at,
		})
	}
	note := supplierCreditNote{
		ID: creditNoteID(req.ReturnID), ReceiptID: rec.ID, BillID: bill.ID, ReturnID: req.ReturnID,
		SupplierID: firstNonBlank(bill.SupplierID, rec.SupplierID), SupplierName: rec.SupplierName,
		Currency: firstNonBlank(bill.Currency, rec.Currency), Date: returnedAt, Items: items, ReturnedValue: value,
		Reference: "Return from " + firstNonBlank(rec.Number, rec.ID),
		Notes:     strings.TrimSpace("Goods sent back from receipt " + firstNonBlank(rec.Number, rec.ID) + "\n" + req.Reason),
	}
	if err := r.receipts.CreateSupplierCreditNote(ctx, scope, note); err != nil {
		return "", "", err
	}
	return "", note.ID, nil
}

// billItemFor is the place of receipt line i on the bill, -1 when it is not
// billed: the bill lists the receipt's
// lines in order, less the lines an earlier return took off a draft bill whole
// (lines carry what went back before this return), else the first line of the
// same product and variant.
func billItemFor(items []map[string]any, lines []receiptLine, i int) int {
	l := lines[i]
	matches := func(it map[string]any) bool {
		return conv.AsString(it["product_id"]) == l.ProductID &&
			firstNonBlank(conv.AsString(it["variant_id"]), conv.AsString(it["product_variant_id"])) == l.VariantID
	}
	if len(items) == len(lines) && matches(items[i]) {
		return i
	}
	kept, at := 0, -1
	for j, other := range lines {
		if j == i {
			at = kept
		}
		if money.Round(other.ReturnedQuantity, money.MaxDecimals) < money.Round(other.Quantity, money.MaxDecimals) {
			kept++
		}
	}
	if len(items) == kept && at >= 0 && at < len(items) && matches(items[at]) {
		return at
	}
	return slices.IndexFunc(items, matches)
}

// billWithoutReturned is the draft bill's lines less the returned quantities.
func billWithoutReturned(items []map[string]any, lines []receiptLine, picks []returnedLine) ([]map[string]any, error) {
	out := make([]map[string]any, len(items))
	for i, it := range items {
		out[i] = map[string]any{}
		for k, v := range it {
			out[i][k] = v
		}
	}
	for _, p := range picks {
		at := billItemFor(out, lines, p.Line)
		if at < 0 {
			return nil, apperr.Conflict(fmt.Sprintf("the receipt's bill has no line for receipt line %d", p.Line+1))
		}
		item := out[at]
		qty := money.Round(conv.ToFloat64(item["quantity"])-p.Quantity, money.MaxDecimals)
		if qty < 0 {
			return nil, apperr.Conflict("the receipt's bill bills fewer units than are sent back; correct the bill first")
		}
		unit := conv.ToFloat64(item["unit_price"])
		stored := maps.Clone(item)
		item["quantity"] = qty
		item["subtotal"] = unit * qty
		packs.Carry(stored, item, qty)
		delete(item, "line_total")
	}
	kept := out[:0]
	for _, it := range out {
		if conv.ToFloat64(it["quantity"]) > 0 {
			kept = append(kept, it)
		}
	}
	return kept, nil
}
