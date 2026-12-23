package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// billLine is a bill line's quantity and net value (ex tax) in base currency.
type billLine struct {
	Key   string
	Qty   float64
	Value float64
	// Landed marks a line without a product that bills a landed cost (freight,
	// duty) already allocated into stock: it clears the landed-cost account.
	Landed bool
	// Where a line without stock is booked (bill_coding.go): an account, or
	// the fixed asset it buys. Index and Name are the line's own.
	Index                  int
	Name                   string
	AccountID              string
	FixedAsset             bool
	AssetID, AssetCategory string
	// CreditedLine is the bill line a supplier credit note's asset line credits.
	CreditedLine int
	CostCenterID string
}

// billLinesFromItems reads a bill's items as (product, quantity, net value in
// base currency). Net is the line subtotal, else quantity x unit price less the
// line discount. A line for a product in stockless (one that keeps no stock,
// like a service) is never received: it reads as a line without a product.
func billLinesFromItems(items any, fx documentFX, stockless map[string]bool) ([]billLine, error) {
	rows, err := decodeRowArray(items)
	if err != nil {
		return nil, err
	}
	out := make([]billLine, 0, len(rows))
	for i, r := range rows {
		productID := strings.TrimSpace(crud.Stringify(r["product_id"]))
		landed := false
		if productID == "" {
			productID = billLineWithoutProduct + crud.Stringify(r["description"]) + crud.Stringify(r["product_name"])
			landed = conv.ToBool(r["landed_cost"])
		} else if stockless[productID] {
			productID = billLineWithoutProduct + productID
		}
		qty := conv.ToFloat64(r["quantity"])
		var net float64
		if v, ok := r["subtotal"]; ok && v != nil && crud.Stringify(v) != "" {
			net = conv.ToFloat64(v)
		} else {
			discount := conv.ToFloat64(r["discount"])
			if discount == 0 {
				discount = conv.ToFloat64(r["discount_amount"])
			}
			net = packs.Gross(r) - discount
		}
		line := billLine{
			Key:    productKey(productID, firstNonEmptyString(crud.Stringify(r["variant_id"]), crud.Stringify(r["product_variant_id"]))),
			Qty:    qty,
			Value:  fx.toBase(net),
			Landed: landed,
		}
		billLineCoding(&line, i, r)
		out = append(out, line)
	}
	return out, nil
}

// billLineWithoutProduct is the key prefix of a bill line that names no
// product (a service, freight): it is never matched to received goods.
const billLineWithoutProduct = "line:"

// billHasProductLines reports whether a bill has a line for a product that
// keeps stock.
func billHasProductLines(items any, stockless map[string]bool) (bool, error) {
	lines, err := billLinesFromItems(items, documentFX{}, stockless)
	if err != nil {
		return false, err
	}
	for _, l := range lines {
		if !strings.HasPrefix(l.Key, billLineWithoutProduct) {
			return true, nil
		}
	}
	return false, nil
}

// matchBillToReceipt splits a bill into the received-goods accrual it clears
// (billed quantity at the value booked per received unit) and the value of
// its lines without a product. Bill lines match receipt lines by product and
// variant, or by product alone when the bill line names no variant; the prior
// bills' lines consume their quantities first. Product lines billing more
// than was received and not yet billed are returned in unreceived.
func matchBillToReceipt(lines []billLine, acc receiptAccrual, prior []billLine) (relieved, nonStock float64, unreceived []string) {
	type bucket struct{ qty, value, used float64 }
	byKey := map[string]*bucket{}
	byProduct := map[string][]string{}
	for _, l := range acc.Lines {
		b := byKey[l.Key]
		if b == nil {
			b = &bucket{}
			byKey[l.Key] = b
			product := strings.SplitN(l.Key, "|", 2)[0]
			byProduct[product] = append(byProduct[product], l.Key)
		}
		b.qty += l.Qty
		b.value += l.Value
	}
	for _, keys := range byProduct {
		sort.Strings(keys)
	}
	take := func(b *bucket, want float64) float64 {
		if b.qty <= 0 || want <= 0 {
			return 0
		}
		q := math.Min(want, b.qty-b.used)
		if q <= 0 {
			return 0
		}
		b.used += q
		return q * b.value / b.qty
	}
	// match returns the accrued value the line clears and the quantity it
	// bills beyond what is left to bill.
	match := func(l billLine) (float64, float64) {
		keys := []string{l.Key}
		if strings.HasSuffix(l.Key, "|") {
			keys = byProduct[strings.TrimSuffix(l.Key, "|")]
		}
		var value float64
		remaining := l.Qty
		for _, k := range keys {
			b := byKey[k]
			if b == nil {
				continue
			}
			before := b.used
			value += take(b, remaining)
			remaining -= b.used - before
		}
		return value, remaining
	}
	var priorValue float64
	for _, l := range prior {
		value, _ := match(l)
		priorValue += value
	}
	for _, l := range lines {
		if strings.HasPrefix(l.Key, billLineWithoutProduct) {
			nonStock += l.Value
			continue
		}
		value, excess := match(l)
		if excess > 1e-9 {
			unreceived = append(unreceived, strings.SplitN(l.Key, "|", 2)[0])
		}
		relieved += value
	}
	// This bill clears what all bills so far clear, rounded, less what the
	// earlier ones cleared, rounded: the bills of a receipt then clear exactly
	// its accrual. Rounding each bill's share on its own left a minor unit on
	// goods-received-not-invoiced (100.01 billed in two halves cleared 100.02).
	relieved = money.Round(priorValue+relieved, acc.Decimals) - money.Round(priorValue, acc.Decimals)
	return money.Round(relieved, acc.Decimals), money.Round(nonStock, acc.Decimals), unreceived
}

// priorBilledLines are the lines of the other bills already posted for the
// same goods receipt (or, for a bill naming only its purchase order, the same
// order): they cleared their share of the accrual.
func (s *DefaultService) priorBilledLines(ctx context.Context, tenantID, companyID string, raw map[string]any) ([]billLine, error) {
	// An Invoice list carries no invoice_type, currency, rate or lines unless
	// asked: without them every prior bill reads as a sales invoice and is
	// skipped, so a receipt could be billed (and its accrual cleared) twice.
	filters := map[string]any{
		"tenant_id": tenantID, "company_id": companyID,
		"__fields": []string{"id", "invoice_type", "status", "invoice_number", "currency", "exchange_rate", "items"},
	}
	if grID := crud.Stringify(raw["goods_receipt_id"]); grID != "" {
		filters["goods_receipt_id"] = grID
	} else {
		filters["purchase_order_id"] = crud.Stringify(raw["purchase_order_id"])
	}
	rows, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, listErr := s.Repo().List(ctx, "Invoice", pagination.SkipTotal(filters), limit, offset)
		return page, listErr
	})
	if err != nil {
		return nil, fmt.Errorf("list prior bills: %w", err)
	}
	self := crud.Stringify(raw["id"])
	var out []billLine
	var base string
	baseLoaded := false
	for _, r := range rows {
		id := crud.Stringify(r["id"])
		if id == "" || id == self || !rowInScope(r, tenantID, companyID) ||
			invoicekind.Classify(crud.Stringify(r["invoice_type"])) != invoicekind.Purchase {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(crud.Stringify(r["status"]))) {
		case "voided", "void", "cancelled", "canceled":
			continue
		}
		j, err := s.financeRepo.GetJournalByDedupeKey(ctx, tenantID, companyID, documentJournalKey("invoice", id))
		if err != nil {
			return nil, fmt.Errorf("prior bill journal lookup: %w", err)
		}
		if j == nil {
			continue
		}
		voided, err := s.financeRepo.GetJournalByDedupeKey(ctx, tenantID, companyID, documentJournalKey("invoice_void", id))
		if err != nil {
			return nil, fmt.Errorf("prior bill reversal lookup: %w", err)
		}
		if voided != nil {
			continue
		}
		if !baseLoaded {
			base, err = s.companyBaseCurrency(ctx, tenantID, companyID)
			if err != nil {
				return nil, err
			}
			baseLoaded = true
		}
		fx, err := storedBillFX(r, base)
		if err != nil {
			return nil, err
		}
		lines, err := billLinesFromItems(r["items"], fx, nil)
		if err != nil {
			return nil, err
		}
		out = append(out, lines...)
	}
	return out, nil
}

// storedBillFX converts a prior bill at the rate stored on that bill, into
// the company base currency the receipt accrual was booked in.
func storedBillFX(row map[string]any, base string) (documentFX, error) {
	cur := documentCurrency(row, base)
	fx := documentFX{Currency: cur, Base: base, Rate: 1}
	if cur == base {
		return fx, nil
	}
	rate := conv.ToFloat64(row["exchange_rate"])
	if rate <= 0 {
		return fx, apperr.Validation(fmt.Sprintf("bill %s is in %s and has no exchange rate, so it cannot be matched to the receipt", crud.Stringify(row["invoice_number"]), cur))
	}
	fx.Foreign = true
	fx.Rate = rate
	return fx, nil
}

// receivedGoodsBillLines posts a bill for goods received into stock: it
// clears the goods received not invoiced accrual at the value booked at
// receipt, the difference between the bill and that value goes to purchase
// price variance, lines without a product to the accounts they are booked to
// and tax to input tax; AP takes the bill total. The bill must list what it bills;
// a product line billing goods that were not received, or were already
// billed, is refused.
func (s *DefaultService) receivedGoodsBillLines(
	ctx context.Context,
	tenantID, companyID string,
	invoice *types.Invoice,
	acc receiptAccrual,
	prior []billLine,
	lines []billLine,
	net, taxAmount float64,
	apAccount, inputTaxAccount string,
	assets *[]codedAmount,
) ([]types.TransactionLedger, error) {
	invoiceNumber := invoice.InvoiceNumber
	if len(lines) == 0 {
		return nil, apperr.Validation(fmt.Sprintf("purchase invoice %s is for received goods; list the billed lines so they can be matched to the receipt", invoiceNumber))
	}
	relieved, nonStock, unreceived := matchBillToReceipt(lines, acc, prior)
	if len(unreceived) > 0 {
		return nil, apperr.Validation(fmt.Sprintf(
			"purchase invoice %s bills more of product %s than was received and not yet billed on its goods receipt or purchase order; receive the goods first or correct the quantity",
			invoiceNumber, strings.Join(unreceived, ", ")))
	}
	d := acc.Decimals
	variance := money.Round(net-relieved-nonStock, d)

	var entries []types.TransactionLedger
	add := func(accountID, accountType string, amount float64, note string) {
		if math.Abs(amount) < halfMinor(d) {
			return
		}
		e := types.TransactionLedger{
			BaseModel: types.BaseModel{TenantID: tenantID, CompanyID: companyID},
			AccountID: accountID, AccountType: accountType, SupplierID: invoice.SupplierID, Notes: note,
		}
		if amount > 0 {
			e.Debit = amount
		} else {
			e.Credit = -amount
		}
		e.Amount = math.Abs(amount)
		entries = append(entries, e)
	}
	if relieved > 0 {
		grni, err := s.postingAccount(ctx, tenantID, companyID, plugincaps.GoodsReceivedNotInvoicedAccount)
		if err != nil {
			return nil, err
		}
		add(grni, plugincaps.GoodsReceivedNotInvoicedAccount, relieved, "Goods received, invoiced by purchase invoice "+invoiceNumber)
	}
	var landed float64
	for _, l := range lines {
		if l.Landed {
			landed += l.Value
		}
	}
	landed = money.Round(landed, d)
	if math.Abs(landed) >= halfMinor(d) {
		clearing, err := s.postingAccount(ctx, tenantID, companyID, landedCostClearingAccount)
		if err != nil {
			return nil, err
		}
		add(clearing, landedCostClearingAccount, landed, "Landed costs billed by purchase invoice "+invoiceNumber)
	}
	if expensed := money.Round(nonStock-landed, d); math.Abs(expensed) >= halfMinor(d) {
		coded, err := s.codedLedgerLines(ctx, tenantID, companyID, invoice.SupplierID, "Non-stock lines of purchase invoice "+invoiceNumber,
			expensedLines(lines, true), expensed, d, assets)
		if err != nil {
			return nil, err
		}
		entries = append(entries, coded...)
	}
	if math.Abs(variance) >= halfMinor(d) {
		ppv, err := s.postingAccount(ctx, tenantID, companyID, "purchase_price_variance")
		if err != nil {
			return nil, err
		}
		add(ppv, "purchase_price_variance", variance, "Purchase price variance for purchase invoice "+invoiceNumber)
	}
	add(inputTaxAccount, "input_tax", taxAmount, "Input tax for purchase invoice "+invoiceNumber)
	add(apAccount, "accounts_payable", -money.Round(net+taxAmount, d), "AP for purchase invoice "+invoiceNumber)
	return entries, nil
}

// landedCostClearingAccount is credited when landed costs are allocated into
// stock (inventory's allocateLandedCosts) and debited by the bill lines that
// charge them, so the carrier's or customs' bill is not expensed again.
const landedCostClearingAccount = "landed_cost_clearing"

// stocklessBillProducts are the bill's products that keep no stock, like a
// service: they are never received, so their lines are billed as expenses.
func (s *DefaultService) stocklessBillProducts(ctx context.Context, items any) (map[string]bool, error) {
	rows, err := decodeRowArray(items)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	if s.catalog == nil {
		return out, nil
	}
	seen := map[string]bool{}
	for _, r := range rows {
		id := strings.TrimSpace(crud.Stringify(r["product_id"]))
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		product, err := s.catalog.GetProductRecord(ctx, id)
		if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			return out, nil
		}
		if apperr.IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if product != nil && product["track_inventory"] != nil && !conv.ToBool(product["track_inventory"]) {
			out[id] = true
		}
	}
	return out, nil
}

// landedShare is the part of a bill's net value (after its discount) that its
// landed-cost lines charge: their share of the lines' value.
func landedShare(lines []billLine, net float64, decimals int) float64 {
	var all, landed float64
	for _, l := range lines {
		all += l.Value
		if l.Landed {
			landed += l.Value
		}
	}
	if landed <= 0 || all <= 0 {
		return 0
	}
	return money.Round(math.Min(net, net*landed/all), decimals)
}
