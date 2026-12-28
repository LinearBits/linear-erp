package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/taxsettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// creditCounts reports whether a credit note in this status credits its
// invoice: an issued one does; a draft, a cancelled or a voided one does not.
func creditCounts(status string) bool {
	switch status {
	case "draft", "cancelled", "canceled", "voided", "void":
		return false
	}
	return true
}

// creditedKindOf is the kind of invoice a credit note credits.
func creditedKindOf(kind invoicekind.Kind) invoicekind.Kind {
	if kind == invoicekind.PurchaseCredit {
		return invoicekind.Purchase
	}
	return invoicekind.Sales
}

// guardCreditedInvoice checks a credit note's credited_invoice_id: an issued
// invoice of the same kind and party in this company. Once the note is issued,
// the issued credit notes of that invoice may credit at most its total. The
// credited invoice stays locked to the end of the transaction, so two notes
// issued at once cannot both take what is left.
func (s *DefaultService) guardCreditedInvoice(ctx context.Context, id string, doc map[string]any) error {
	creditedID := strings.TrimSpace(conv.AsString(doc["credited_invoice_id"]))
	if creditedID == "" {
		return nil
	}
	kind := invoicekind.Classify(conv.AsString(doc["invoice_type"]))
	if !kind.IsCredit() {
		return apperr.Validation("only a credit note credits an invoice")
	}
	if creditedID == strings.TrimSpace(id) {
		return apperr.Validation("a credit note cannot credit itself")
	}
	scope := tenant.FromContext(ctx)
	tenantID := firstNonBlank(conv.AsString(doc["tenant_id"]), scope.TenantID)
	companyID := firstNonBlank(conv.AsString(doc["company_id"]), scope.CompanyID)
	original, err := s.lockInvoiceRow(ctx, tenantID, companyID, creditedID)
	if err != nil {
		return err
	}
	if original == nil {
		return apperr.Validation("the credited invoice was not found in this company")
	}
	base := creditedKindOf(kind)
	if invoicekind.Classify(conv.AsString(original["invoice_type"])) != base {
		if base == invoicekind.Purchase {
			return apperr.Validation("a supplier credit note credits a supplier bill")
		}
		return apperr.Validation("a credit note credits a sales invoice")
	}
	partyField, partyName := "customer_id", "customer"
	if base == invoicekind.Purchase {
		partyField, partyName = "supplier_id", "supplier"
	}
	if strings.TrimSpace(conv.AsString(original[partyField])) != strings.TrimSpace(conv.AsString(doc[partyField])) {
		return apperr.Validation("a credit note credits an invoice of the same " + partyName)
	}
	// The cap below compares the two totals, and the note settles the invoice:
	// both are in the invoice's currency.
	baseCurrency, err := s.companyBaseCurrency(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	if invoiceCurrency := documentCurrency(original, baseCurrency); documentCurrency(doc, baseCurrency) != invoiceCurrency {
		return apperr.Validation("a credit note is in the currency of the invoice it credits (" + invoiceCurrency + ")")
	}
	if !creditCounts(invoiceStatusOf(original)) {
		return apperr.Validation("only an issued invoice can be credited")
	}
	if !creditCounts(invoiceStatusOf(doc)) {
		return nil
	}
	if err := touchCreditedInvoice(ctx, tenantID, creditedID); err != nil {
		return err
	}

	credited, creditedNet, returned, err := s.creditedSoFar(ctx, tenantID, companyID, creditedID, id)
	if err != nil {
		return err
	}
	if err := refuseReturnedBeyondInvoiced(original, returned, doc["items"]); err != nil {
		return err
	}
	d := allocDecimals(original)
	invoiceTotal := conv.ToFloat64(original["total"])
	left := money.Round(invoiceTotal-credited, d)
	this := conv.ToFloat64(doc["total"])
	// Each note rounds its own tax. Where tax is added on top of the prices,
	// notes that credit an invoice in parts can add up to a minor unit or two
	// more tax than the invoice charged (three notes of 0.33 at 14% carry
	// 0.05 each; the invoice of 1.00 carried 0.14), and the note that credits
	// the last of it was refused. A note whose goods are within what is left
	// before tax gives back the tax that is left, no more.
	// Only there: where prices include tax a note's total is its prices, and
	// only by the unit or so per line that rounding can add.
	pricesIncludeTax, err := s.creditPricesIncludeTax(ctx, companyID, kind, doc)
	if err != nil {
		return err
	}
	if over := money.ToMinor(credited+this, d) - money.ToMinor(invoiceTotal, d); over > 0 &&
		over <= int64(len(conv.ExtractItems(doc["items"]))) &&
		money.ToMinor(creditedNet+conv.ToFloat64(doc["subtotal"]), d) <= money.ToMinor(conv.ToFloat64(original["subtotal"]), d) &&
		!pricesIncludeTax &&
		trimCreditNoteTax(doc, money.FromMinor(over, d), d) {
		this = conv.ToFloat64(doc["total"])
	}
	// The note that credits the last of a bill before tax gives back the tax
	// that is left too: a bill priced with tax included backs it out of the
	// prices, which can come to a minor unit more than the rate on the amount.
	if short := money.ToMinor(invoiceTotal, d) - money.ToMinor(credited+this, d); kind == invoicekind.PurchaseCredit && short > 0 &&
		short <= int64(len(conv.ExtractItems(doc["items"]))) &&
		money.ToMinor(creditedNet+conv.ToFloat64(doc["subtotal"]), d) == money.ToMinor(conv.ToFloat64(original["subtotal"]), d) {
		addCreditNoteTax(doc, money.FromMinor(short, d), d)
		this = conv.ToFloat64(doc["total"])
	}
	if money.ToMinor(credited+this, d) > money.ToMinor(invoiceTotal, d) {
		number := firstNonBlank(conv.AsString(original["invoice_number"]), "the invoice")
		if left <= 0 {
			return apperr.Validation(fmt.Sprintf("%s is already fully credited", number))
		}
		amount := func(v float64) string {
			if cur := strings.TrimSpace(conv.AsString(original["currency"])); cur != "" {
				return fmt.Sprintf("%s %.*f", cur, d, v)
			}
			return fmt.Sprintf("%.*f", d, v)
		}
		return apperr.Validation(fmt.Sprintf("this credit note is %s but only %s of %s is left to credit",
			amount(money.Round(this, d)), amount(left), number))
	}
	return nil
}

// touchCreditedInvoice writes the locked credited invoice. Transactions run at
// repeatable read, where the row lock alone does not reveal a credit note that
// another transaction issued after this one's snapshot: both would pass the cap.
// With the row written, the later of two concurrent issues fails to serialize
// instead; its transaction is retried and then sees the first note.
func touchCreditedInvoice(ctx context.Context, tenantID, invoiceID string) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE invoices SET updated_at = updated_at WHERE id = $1 AND tenant_id::text = $2`,
		invoiceID, tenantID); err != nil {
		return fmt.Errorf("lock credited invoice: %w", err)
	}
	return nil
}

// pricesIncludeTax reports whether the company's prices include tax (true
// when the company is missing: the stricter reading for the credit cap).
func (s *DefaultService) pricesIncludeTax(ctx context.Context, companyID string) (bool, error) {
	company, err := s.Repo().Get(ctx, "Company", companyID)
	if err != nil && !apperr.IsClientStatus(err) {
		return true, fmt.Errorf("read whether the company's prices include tax: %w", err)
	}
	if err != nil || company == nil {
		//nolint:nilerr // intentional fallback/not-found return
		return true, nil
	}
	return conv.ToBool(company["prices_include_tax"]), nil
}

// creditPricesIncludeTax reports whether a credit note's prices include tax: a
// supplier's as the note or the purchase setting says, a customer's as the
// company's prices do.
func (s *DefaultService) creditPricesIncludeTax(ctx context.Context, companyID string, kind invoicekind.Kind, doc map[string]any) (bool, error) {
	if kind != invoicekind.PurchaseCredit {
		return s.pricesIncludeTax(ctx, companyID)
	}
	if basis, stated := billPricesIncludeTax(doc); stated {
		return basis, nil
	}
	return taxsettings.PurchasePricesIncludeTax(ctx, s.Repo(), companyID)
}

// addCreditNoteTax adds missing to a credit note's tax, on the line and the
// rule that carry the most of it. A note without tax is left as it is.
func addCreditNoteTax(doc map[string]any, missing float64, decimals int) {
	items := conv.ExtractItems(doc["items"])
	item := largestAmount(items, "tax_amount")
	if item == nil {
		return
	}
	item["tax_amount"] = money.Round(conv.ToFloat64(item["tax_amount"])+missing, decimals)
	if rule := largestAmount(conv.ExtractItems(item["taxes"]), "amount"); rule != nil {
		rule["amount"] = money.Round(conv.ToFloat64(rule["amount"])+missing, decimals)
	}
	doc["items"] = items
	doc["tax"] = money.Round(conv.ToFloat64(doc["tax"])+missing, decimals)
	doc["total"] = money.Round(conv.ToFloat64(doc["total"])+missing, decimals)
	if _, has := doc["balance_due"]; has {
		doc["balance_due"] = money.Round(conv.ToFloat64(doc["total"])-conv.ToFloat64(doc["amount_paid"]), decimals)
	}
}

// largestAmount is the row with the most in field, nil when none has any.
func largestAmount(rows []any, field string) map[string]any {
	var out map[string]any
	var most float64
	for _, raw := range rows {
		if row, ok := raw.(map[string]any); ok && conv.ToFloat64(row[field]) > most {
			out, most = row, conv.ToFloat64(row[field])
		}
	}
	return out
}

// trimCreditNoteTax takes excess off a credit note's tax (and so its total):
// off the line carrying the most tax, spread across that line's rules, so the
// lines, the tax entries and the document stay in step. False when the note
// carries less tax than the excess.
func trimCreditNoteTax(doc map[string]any, excess float64, decimals int) bool {
	tax := conv.ToFloat64(doc["tax"])
	if excess <= 0 || money.ToMinor(tax, decimals) < money.ToMinor(excess, decimals) {
		return false
	}
	items := conv.ExtractItems(doc["items"])
	best, bestTax := -1, 0.0
	for i, raw := range items {
		if item, ok := raw.(map[string]any); ok {
			if t := conv.ToFloat64(item["tax_amount"]); t > bestTax {
				best, bestTax = i, t
			}
		}
	}
	if best < 0 || money.ToMinor(bestTax, decimals) < money.ToMinor(excess, decimals) {
		return false
	}
	item := items[best].(map[string]any)
	item["tax_amount"] = money.Round(bestTax-excess, decimals)
	trimRuleTaxes(conv.ExtractItems(item["taxes"]), excess, decimals)
	doc["items"] = items
	doc["tax"] = money.Round(tax-excess, decimals)
	doc["total"] = money.Round(conv.ToFloat64(doc["total"])-excess, decimals)
	// What is due follows the total (an unissued or just-issued note has
	// nothing applied yet; one being re-saved keeps what was).
	if _, has := doc["balance_due"]; has {
		doc["balance_due"] = money.Round(conv.ToFloat64(doc["total"])-conv.ToFloat64(doc["amount_paid"]), decimals)
	}
	return true
}

// trimRuleTaxes takes excess off a line's per-rule taxes in proportion to
// each rule's amount (largest remainder), so the rules still sum to the
// line's trimmed tax. No rule goes below zero.
func trimRuleTaxes(rules []any, excess float64, decimals int) {
	weights := make([]float64, len(rules))
	var available int64
	for i, raw := range rules {
		if rule, ok := raw.(map[string]any); ok {
			if a := money.ToMinor(conv.ToFloat64(rule["amount"]), decimals); a > 0 {
				weights[i] = float64(a)
				available += a
			}
		}
	}
	if available == 0 {
		return
	}
	cut := min(money.ToMinor(excess, decimals), available)
	for i, part := range money.Allocate(cut, weights) {
		if part == 0 {
			continue
		}
		rule := rules[i].(map[string]any)
		left := money.ToMinor(conv.ToFloat64(rule["amount"]), decimals) - part
		rule["amount"] = money.FromMinor(left, decimals)
	}
}

// creditedSoFar is what the other issued credit notes of an invoice credit:
// their totals, their amounts before tax, and what they put back into stock.
func (s *DefaultService) creditedSoFar(ctx context.Context, tenantID, companyID, invoiceID, self string) (float64, float64, map[string]float64, error) {
	const pageSize int32 = 200
	total, net := 0.0, 0.0
	returned := map[string]float64{}
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.Repo().List(ctx, "Invoice", map[string]any{
			"tenant_id": tenantID, "company_id": companyID, "credited_invoice_id": invoiceID,
			"__skip_total": true, "__fields": []string{"id", "status", "total", "subtotal", "items"},
		}, pageSize, offset)
		if err != nil {
			return 0, 0, nil, fmt.Errorf("list credit notes of invoice: %w", err)
		}
		for _, row := range rows {
			if strings.TrimSpace(conv.AsString(row["id"])) == strings.TrimSpace(self) || !creditCounts(invoiceStatusOf(row)) {
				continue
			}
			total += conv.ToFloat64(row["total"])
			net += conv.ToFloat64(row["subtotal"])
			for key, qty := range restockedQuantities(row["items"]) {
				returned[key] += qty
			}
		}
		if int32(len(rows)) < pageSize {
			return total, net, returned, nil
		}
	}
}

// creditLineKey names a product line: product and variant.
func creditLineKey(l invoiceLine) string {
	return strings.TrimSpace(l.ProductID) + "|" + strings.TrimSpace(l.VariantID)
}

// creditBatchKey names one batch of a product line.
func creditBatchKey(l invoiceLine, batchNumber string) string {
	return creditLineKey(l) + "|batch|" + strings.TrimSpace(batchNumber)
}

func decodeCreditLines(raw any) []invoiceLine {
	var lines []invoiceLine
	if items := conv.ExtractItems(raw); items != nil {
		_ = conv.ToStruct(items, &lines)
	}
	return lines
}

// guardCreditNoteRestock lets a credit note put goods back into stock only
// against the invoice they were sold on, whose cap (returnedBeyondInvoiced)
// stops the same goods coming back twice. A POS sale's goods come back with a
// POS return, which restocks and refunds them and which that cap cannot see,
// so a credit note of a POS sale's invoice restocks nothing.
func (s *DefaultService) guardCreditNoteRestock(ctx context.Context, tenantID, companyID string, note map[string]any) error {
	if len(restockedQuantities(note["items"])) == 0 {
		return nil
	}
	creditedID := strings.TrimSpace(conv.AsString(note["credited_invoice_id"]))
	if creditedID == "" {
		return apperr.Validation("a credit note that puts goods back in stock names the invoice they were sold on")
	}
	original, err := s.lockInvoiceRow(ctx, tenantID, companyID, creditedID)
	if err != nil {
		return err
	}
	if original != nil && invoiceIsPOSSale(original) {
		return apperr.Validation("these goods were sold at the till: take them back with a POS return, which restocks them and refunds the sale")
	}
	return nil
}

// restockedQuantities is what a credit note puts back into stock, by line and
// by batch of a line.
func restockedQuantities(raw any) map[string]float64 {
	out := map[string]float64{}
	for _, l := range decodeCreditLines(raw) {
		if l.Restock && strings.TrimSpace(l.ProductID) != "" && l.Quantity > 0 {
			out[creditLineKey(l)] += l.Quantity
			for _, b := range l.Batches {
				out[creditBatchKey(l, b.BatchNumber)] += b.Quantity
			}
		}
	}
	return out
}

// returnedBeyondInvoiced reports the first product a credit note would
// restock past what the invoice sold, counting the invoice's earlier notes:
// crediting six knives of an invoice for five would put a knife that never
// left into stock. A batch is held to what the invoice shipped of it, when the
// invoice says which batches it shipped.
func returnedBeyondInvoiced(invoiceItems any, returnedBefore map[string]float64, noteItems any) (string, bool) {
	sold := map[string]float64{}
	shippedBatches := map[string]bool{}
	for _, l := range decodeCreditLines(invoiceItems) {
		if l.NoStock {
			continue
		}
		sold[creditLineKey(l)] += l.Quantity
		for _, b := range l.Batches {
			sold[creditBatchKey(l, b.BatchNumber)] += b.Quantity
			shippedBatches[creditLineKey(l)] = true
		}
	}
	names := map[string]string{}
	this := map[string]float64{}
	for _, l := range decodeCreditLines(noteItems) {
		if !l.Restock || strings.TrimSpace(l.ProductID) == "" || l.Quantity <= 0 {
			continue
		}
		name := firstNonBlank(l.ProductName, "of a product")
		this[creditLineKey(l)] += l.Quantity
		names[creditLineKey(l)] = name
		if !shippedBatches[creditLineKey(l)] {
			continue
		}
		for _, b := range l.Batches {
			key := creditBatchKey(l, b.BatchNumber)
			this[key] += b.Quantity
			names[key] = name + " of batch " + strings.TrimSpace(b.BatchNumber)
		}
	}
	for key, qty := range this {
		if returnedBefore[key]+qty > sold[key]+1e-9 {
			return names[key], true
		}
	}
	return "", false
}

func firstNonBlank(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
