package receiving

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// receiptBillID is the id of the draft supplier bill a goods receipt leaves.
func receiptBillID(receiptID string) string { return "bill-" + receiptID }

// headBillID is the receipt's draft bill id, empty when the company drafts no
// bill per receipt.
func headBillID(head receiptHead) string {
	if head.NoBill {
		return ""
	}
	return receiptBillID(head.ID)
}

var billTermsRe = regexp.MustCompile(`(?i)^(?:(?:\d+/\d+\s+)?net[ _-]*)?(\d+)(?:\s*days?)?$`)

// billPaymentTerms are an order's payment terms as its bill takes them:
// "net_30", "Net 30", "30" or words without a number ("immediate"). Terms
// finance cannot read ("50% advance") are left off, so the bill falls back to
// the supplier's or the company's instead of failing the receipt.
func billPaymentTerms(raw string) string {
	terms := strings.TrimSpace(raw)
	if terms == "" || !strings.ContainsAny(terms, "0123456789") {
		return terms
	}
	m := billTermsRe.FindStringSubmatch(terms)
	if m == nil {
		return ""
	}
	if days, err := strconv.Atoi(m[1]); err != nil || days < 1 || days > 3650 {
		return ""
	}
	return terms
}

// receiptBill is the draft supplier bill of a posted goods receipt: its lines
// at their allocated order price, in the receipt's currency, linked to the
// receipt. Accounts payable checks it against the supplier's invoice and
// issues it; finance prices its tax and numbers it then, and matching it to
// the receipt clears the goods received not invoiced accrual.
func receiptBill(head receiptHead, lines []receiptLine, decimals int, supplierRef, notes string) draftBill {
	bill := draftBill{
		ID:           receiptBillID(head.ID),
		ReceiptID:    head.ID,
		SupplierID:   head.SupplierID,
		SupplierName: head.SupplierName,
		SupplierRef:  strings.TrimSpace(supplierRef),
		PaymentTerms: billPaymentTerms(head.PaymentTerms),
		Currency:     head.Currency,
		Date:         head.ReceivedAt,
		// Without an order the lines are at the costs stock went in at,
		// which are before tax.
		PricesExcludeTax: strings.TrimSpace(head.PurchaseOrderID) == "",
	}
	reference := "Goods receipt " + head.Number
	bill.Reference = head.Number
	if head.PurchaseOrderNumber != "" {
		reference += " for " + head.PurchaseOrderNumber
		bill.Reference += " / " + head.PurchaseOrderNumber
	}
	bill.Notes = strings.TrimSpace(reference + "\n" + strings.TrimSpace(notes))
	for _, l := range lines {
		unitPrice := max(l.BillUnitPrice, l.UnitCost)
		subtotal := money.Round(l.Quantity*unitPrice, decimals)
		if l.PackCost != nil {
			subtotal = money.Round(l.amount(), decimals)
		}
		if l.BillAmount != nil {
			subtotal = *l.BillAmount
			unitPrice = subtotal / l.Quantity
		}
		item := map[string]any{
			"product_id":   l.ProductID,
			"variant_id":   l.VariantID,
			"product_name": l.ProductName,
			"quantity":     l.Quantity,
			"unit_price":   unitPrice,
			"discount":     0,
			"subtotal":     subtotal,
		}
		if l.PackQuantity > 0 {
			price := unitPrice * l.UnitsPerPack
			if l.PackCost != nil {
				price = *l.PackCost
			} else if l.BillAmount != nil {
				price = subtotal / l.PackQuantity
			}
			item[packs.FieldUnit], item[packs.FieldSize] = l.UnitOfMeasure, l.UnitsPerPack
			item[packs.FieldQuantity], item[packs.FieldPrice] = l.PackQuantity, price
		}
		bill.Items = append(bill.Items, item)
		bill.Total += subtotal
	}
	bill.Total = money.Round(bill.Total, decimals)
	return bill
}

func receiptDocumentTotal(lines []receiptLine, decimals int) (float64, error) {
	var total float64
	for _, line := range lines {
		if !validQuantity(line.Quantity) || !(line.UnitCost >= 0) || math.IsInf(line.UnitCost, 0) {
			return 0, apperr.Validation("receipt has an invalid line amount")
		}
		total += money.Round(line.amount(), decimals)
		if math.IsNaN(total) || math.IsInf(total, 0) {
			return 0, apperr.Validation("receipt total exceeds the supported range")
		}
	}
	return money.Round(total, decimals), nil
}

// postStockAndJournal posts a receipt's stock at its line costs converted to
// base currency (a receipt against a foreign-currency order is valued at the
// rate on the receipt date) and its journal: Dr each product's inventory account /
// Cr goods received not invoiced, once per receipt. The supplier's bill for
// the receipt clears it.
func (r *receiver) postStockAndJournal(ctx context.Context, scope receiptScope, receiptID, receiptNumber string, lines []receiptLine, currency string, receivedAt time.Time) error {
	rate, err := r.baseCurrencyRate(ctx, scope, receiptID, currency, receivedAt)
	if err != nil {
		return err
	}
	// Inventory records one movement per product, variant and warehouse of a
	// reference: lines of the same product are merged at their weighted cost.
	type stockDestination struct{ productID, variantID, warehouseID string }
	var stock []plugincaps.PurchaseReceiveLine
	index := map[stockDestination]int{}
	values := make([]plugincaps.ProductValue, 0, len(lines))
	ids := make([]string, 0, len(lines))
	var total float64
	for _, l := range lines {
		cost := l.UnitCost * rate
		values = append(values, plugincaps.ProductValue{ProductID: l.ProductID, Value: l.amount() * rate})
		ids = append(ids, l.ProductID)
		total += l.Quantity * cost
		if math.IsNaN(total) || math.IsInf(total, 0) {
			return apperr.Validation("receipt total exceeds the supported range")
		}
		key := stockDestination{l.ProductID, l.VariantID, l.WarehouseID}
		if i, ok := index[key]; ok {
			merged := stock[i].Quantity + l.Quantity
			stock[i].UnitCost = (stock[i].UnitCost*stock[i].Quantity + cost*l.Quantity) / merged
			stock[i].Quantity = merged
			stock[i].SerialNumbers = append(stock[i].SerialNumbers, l.SerialNumbers...)
			stock[i].Batches = append(stock[i].Batches, l.batches(l.Quantity)...)
			continue
		}
		index[key] = len(stock)
		stock = append(stock, plugincaps.PurchaseReceiveLine{
			ProductID: l.ProductID, VariantID: l.VariantID, WarehouseID: l.WarehouseID, Quantity: l.Quantity, UnitCost: cost,
			SerialNumbers: slices.Clone(l.SerialNumbers), Batches: l.batches(l.Quantity),
		})
	}
	for i := range stock {
		cost := money.Round(stock[i].UnitCost, 4)
		if stock[i].UnitCost > 0 && cost == 0 {
			return apperr.Validation("receipt stock unit cost is below the supported precision")
		}
		if !validate.NumericFitsScale(cost, 10, 4) {
			return apperr.Validation("receipt stock unit cost exceeds the supported range")
		}
		stock[i].UnitCost = cost
	}
	decimals, err := plugincaps.CompanyDecimals(ctx, r.crud, scope.CompanyID)
	if err != nil {
		return err
	}
	var roundedTotal float64
	for i := range values {
		values[i].Value = money.Round(values[i].Value, decimals)
		roundedTotal += values[i].Value
	}
	roundedTotal = money.Round(roundedTotal, decimals)
	if math.IsNaN(roundedTotal) || math.IsInf(roundedTotal, 0) {
		return apperr.Validation("receipt total exceeds the supported range")
	}
	items, err := plugincaps.BuildReceiptStockItems(stock, plugincaps.ReceiptStockOptions{
		ReferenceID:     receiptID,
		ReferenceNumber: receiptNumber,
		MovementType:    goodsReceiptMovementType,
	})
	if err != nil {
		return err
	}
	stockResult, err := r.inventory.AtomicStockUpdate(ctx, plugincaps.StockUpdateRequest{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, Items: items, MeasureValuation: true, MovedAt: receivedAt,
	})
	if err != nil {
		return err
	}
	accounts, err := plugincaps.InventoryAccounts(ctx, r.crud, scope.TenantID, scope.CompanyID, ids)
	if err != nil {
		return fmt.Errorf("classify received products: %w", err)
	}
	journalLines, err := plugincaps.ReceiptAccrualLines(values, stockResult.ValuationChanges, accounts, roundedTotal, decimals)
	if err != nil {
		return apperr.Conflict(err.Error())
	}
	_, err = plugincaps.PostJournalSideEffect(ctx, r.finance, plugincaps.JournalSideEffectConfig{
		CompanyID:     scope.CompanyID,
		Description:   "Goods receipt " + firstNonBlank(receiptNumber, receiptID),
		DedupeKey:     plugincaps.GoodsReceiptJournalKey(receiptID),
		ReferenceType: "goods_receipt",
		ReferenceID:   receiptID,
		Date:          receivedAt,
		Lines:         journalLines,
		CostSource:    stockCostSource(items),
	})
	return err
}

// stockCostSource is the warehouse the goods moved in, when they all moved in one.
func stockCostSource(items []plugincaps.StockItem) plugincaps.CostSource {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.WarehouseID)
	}
	return plugincaps.CostSource{WarehouseID: plugincaps.OneWarehouse(ids...)}
}

// currencyDecimals is the decimals of a document currency, or of the
// company's base currency when the document names none.
func (r *receiver) currencyDecimals(ctx context.Context, scope receiptScope, currency string) (int, error) {
	if strings.TrimSpace(currency) != "" {
		return money.Decimals(currency), nil
	}
	return plugincaps.CompanyDecimals(ctx, r.crud, scope.CompanyID)
}

func (r *receiver) baseCurrencyRate(ctx context.Context, scope receiptScope, receiptID, currency string, at time.Time) (float64, error) {
	if strings.TrimSpace(currency) == "" {
		return 1, nil
	}
	if at.IsZero() {
		at = time.Now()
	}
	fx, err := r.finance.BaseCurrencyRate(ctx, plugincaps.BaseCurrencyRateRequest{
		TenantID: scope.TenantID, CompanyID: scope.CompanyID, Currency: currency,
		Date: at, Label: "Goods receipt " + receiptID,
	})
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		// Without finance the receipt journal waits; stock in the company's
		// own currency needs no rate, a foreign one cannot be valued.
		base, baseErr := plugincaps.CompanyCurrency(ctx, r.crud, scope.CompanyID)
		if baseErr != nil {
			return 0, baseErr
		}
		if strings.EqualFold(strings.TrimSpace(base), strings.TrimSpace(currency)) {
			return 1, nil
		}
		return 0, apperr.Validation("the order is in " + strings.ToUpper(strings.TrimSpace(currency)) + ": turn on Finance to value its goods at an exchange rate before receiving them")
	}
	if err != nil {
		return 0, err
	}
	if !fx.Foreign {
		return 1, nil
	}
	if !(fx.Rate > 0) || math.IsInf(fx.Rate, 0) {
		return 0, apperr.Validation("the receipt exchange rate must be finite and greater than zero")
	}
	return fx.Rate, nil
}
