package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// IssueCreditNoteRequest credits an issued sales invoice: the lines named,
// each by a quantity and the amount to give back, or, with no lines, all
// that is left to credit.
type IssueCreditNoteRequest struct {
	InvoiceID string                `json:"invoice_id"`
	Reason    string                `json:"reason"`
	Lines     []CreditNoteLineInput `json:"lines,omitempty"`
}

// CreditNoteLineInput credits one invoice line, by its position in the
// invoice's items (from 0). Amount is what to give back before tax and the
// invoice's own discount, up to what is left of the line; left out, it is
// that quantity's share of the line (defaultCreditAmount). Restock puts the
// goods back in stock.
type CreditNoteLineInput struct {
	Line     int      `json:"line"`
	Quantity float64  `json:"quantity"`
	Amount   *float64 `json:"amount,omitempty"`
	Restock  bool     `json:"restock,omitempty"`
}

// IssueCreditNoteResult is the issued credit note and where its credit went:
// off the invoice it credits, onto the customer's other open invoices, or
// left on their account.
type IssueCreditNoteResult struct {
	CreditNoteID     string  `json:"credit_note_id"`
	CreditNoteNumber string  `json:"credit_note_number"`
	InvoiceID        string  `json:"invoice_id"`
	InvoiceNumber    string  `json:"invoice_number"`
	Currency         string  `json:"currency"`
	Total            float64 `json:"total"`
	AppliedToInvoice float64 `json:"applied_to_invoice"`
	AppliedElsewhere float64 `json:"applied_elsewhere"`
	OnAccount        float64 `json:"on_account"`
	InvoiceBalance   float64 `json:"invoice_balance"`
}

const maxCreditNoteReason = 1000

// IssueCreditNote issues a credit note against one sales invoice through the
// invoice service, so it is numbered from the credit note series, priced,
// capped at what is left of the invoice, journaled (revenue and tax reversed,
// the receivable reduced) and applied to the invoice by the invoice hooks.
// Each line may be credited up to what earlier credit notes left of it. A
// till sale's invoice is refused: its goods come back through a POS return,
// and both would give the same sale back.
func (s *DefaultService) IssueCreditNote(ctx context.Context, req IssueCreditNoteRequest) (*IssueCreditNoteResult, error) {
	if err := pluginkit.AuthorizationFromRegistry(s.deps.Registry).CheckPermission(ctx, "invoice", plugincaps.ActionCreate); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.InvoiceID)
	if id == "" {
		return nil, apperr.Validation("invoice_id is required")
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		return nil, apperr.Validation("give the reason for the credit note")
	}
	if len([]rune(reason)) > maxCreditNoteReason {
		return nil, apperr.Validation(fmt.Sprintf("keep the reason under %d characters", maxCreditNoteReason))
	}
	var out IssueCreditNoteResult
	err := s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		port := s.Repo()
		scope := tenant.FromContext(txCtx)
		filters := scopedFilters(scope, map[string]any{"id": id})
		locked, _, err := port.ListForUpdate(txCtx, "Invoice", filters, 1, 0)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return apperr.NotFound("Invoice", id)
		}
		invoice := locked[0]
		// Crediting an invoice reads it: one the user may not see is not found.
		if pluginkit.AuthorizationFromRegistry(s.deps.Registry).CheckPermission(txCtx, "invoice", plugincaps.ActionView) != nil ||
			(s.auth != nil && !s.auth.PassesDataScope(txCtx, "Invoice", invoice)) {
			return apperr.NotFound("Invoice", id)
		}
		if err := checkCreditableInvoice(invoice); err != nil {
			return err
		}
		notes, err := listAllRows(txCtx, port, "Invoice", scopedFilters(scope, map[string]any{
			"credited_invoice_id": id, "invoice_type": invoicekind.TypeCreditNote,
			"__fields": []string{"id", "status", "total", "discount", "items"},
		}))
		if err != nil {
			return err
		}
		notes = issuedCreditNotes(notes)
		currency := strings.TrimSpace(crud.Stringify(invoice["currency"]))
		d := money.Decimals(currency)
		if currency == "" {
			// An invoice without a currency is priced in the company's.
			pricing, err := docpricing.CompanyPricing(txCtx, port, scope.CompanyID, currency)
			if err != nil {
				return err
			}
			d = pricing.Decimals
		}
		lines := creditLinesOf(invoice["items"], notes, d)
		number := firstNonBlankString(crud.Stringify(invoice["invoice_number"]), "the invoice")
		planned, err := planCreditLines(lines, req.Lines, d, currency, number)
		if err != nil {
			return err
		}
		payload := creditNotePayload(invoice, lines, planned, notes, d, reason)
		creator, err := s.salesInvoiceCreator()
		if err != nil {
			return err
		}
		created, err := creator.Create(txCtx, payload)
		if err != nil {
			return err
		}
		noteID := crud.Stringify(created["id"])
		out = IssueCreditNoteResult{
			CreditNoteID: noteID, CreditNoteNumber: crud.Stringify(created["invoice_number"]),
			InvoiceID: id, InvoiceNumber: crud.Stringify(invoice["invoice_number"]), Currency: currency,
			Total: conv.ToFloat64(created["total"]),
		}
		return s.settleCreditNoteResult(txCtx, &out, invoice, created, d)
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// settleCreditNoteResult reads back where the invoice hooks applied the new
// credit note: off the invoice it credits, onto other open invoices, or left
// on the customer's account.
func (s *DefaultService) settleCreditNoteResult(ctx context.Context, out *IssueCreditNoteResult, invoice, created map[string]any, d int) error {
	note, err := s.Repo().Get(ctx, "Invoice", out.CreditNoteID)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if note == nil {
		note = created
	}
	fresh, err := s.Repo().Get(ctx, "Invoice", out.InvoiceID)
	if err != nil && !apperr.IsNotFound(err) {
		return err
	}
	if fresh == nil {
		fresh = invoice
	}
	out.CreditNoteNumber = firstNonBlankString(crud.Stringify(note["invoice_number"]), out.CreditNoteNumber)
	out.Total = money.Round(conv.ToFloat64(note["total"]), d)
	applied := money.Round(conv.ToFloat64(note["amount_paid"]), d)
	out.OnAccount = money.Round(conv.ToFloat64(note["balance_due"]), d)
	out.InvoiceBalance = money.Round(conv.ToFloat64(fresh["balance_due"]), d)
	out.AppliedToInvoice = money.Round(math.Max(0, conv.ToFloat64(invoice["balance_due"])-out.InvoiceBalance), d)
	out.AppliedElsewhere = money.Round(math.Max(0, applied-out.AppliedToInvoice), d)
	return nil
}

func scopedFilters(scope tenant.Scope, filters map[string]any) map[string]any {
	if scope.TenantID != "" {
		filters["tenant_id"] = scope.TenantID
	}
	if scope.CompanyID != "" {
		filters["company_id"] = scope.CompanyID
	}
	return filters
}

// checkCreditableInvoice refuses what a credit note may not credit: anything
// but an issued sales invoice, a till sale's invoice (a POS return gives that
// back), and an invoice another system booked (it refunds its own).
func checkCreditableInvoice(invoice map[string]any) error {
	number := firstNonBlankString(crud.Stringify(invoice["invoice_number"]), "this invoice")
	if invoicekind.Classify(crud.Stringify(invoice["invoice_type"])) != invoicekind.Sales {
		return apperr.Validation("only a sales invoice can be credited; open the invoice the customer was billed on")
	}
	if strings.TrimSpace(crud.Stringify(invoice["sale_id"])) != "" {
		return apperr.Validation(number + " is a till sale; take its goods back with a return at the till, which refunds the sale")
	}
	if strings.TrimSpace(crud.Stringify(invoice["external_source"])) != "" {
		return apperr.Validation(number + " was booked by another system; refund it there")
	}
	switch strings.ToLower(strings.TrimSpace(crud.Stringify(invoice["status"]))) {
	case "sent", "partially_paid", "paid", "overdue":
		return nil
	case "", "draft":
		return apperr.Validation("issue " + number + " before crediting it; a draft can still be edited")
	default:
		return apperr.Validation(number + " is " + crud.Stringify(invoice["status"]) + " and cannot be credited")
	}
}

// issuedCreditNotes keeps the credit notes that credit their invoice: issued
// ones, not drafts, cancelled or voided ones.
func issuedCreditNotes(notes []map[string]any) []map[string]any {
	out := notes[:0:0]
	for _, note := range notes {
		if creditNoteCounts(crud.Stringify(note["status"])) {
			out = append(out, note)
		}
	}
	return out
}

func creditNoteCounts(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "draft", "cancelled", "canceled", "voided", "void":
		return false
	}
	return true
}

// creditLine is one invoice line and what issued credit notes took off it.
// Amounts are in the currency's minor units, after the line's own discount
// and before tax and the invoice's discount.
type creditLine struct {
	item         map[string]any
	name         string
	isProduct    bool
	quantity     float64
	unitPrice    float64
	net          int64
	creditedNet  int64
	creditedQty  float64
	restockedQty float64
}

func (l creditLine) leftNet() int64 { return max(0, l.net-l.creditedNet) }

func (l creditLine) leftQty() float64 { return math.Max(0, l.quantity-l.creditedQty) }

// creditableQty is the most a new credit note may credit of the line: what
// earlier notes left, or the whole quantity when earlier notes only lowered
// its price (their quantity is used up but some of the amount is not).
func (l creditLine) creditableQty() float64 {
	if left := l.leftQty(); left > creditQtyEpsilon {
		return left
	}
	return l.quantity
}

// creditLinesOf applies identified credits to their original lines before
// matching older notes by product or description in invoice order.
func creditLinesOf(items any, notes []map[string]any, d int) []creditLine {
	raw := conv.ExtractItems(items)
	lines := make([]creditLine, 0, len(raw))
	for i, entry := range raw {
		item, _ := entry.(map[string]any)
		if item == nil {
			item = map[string]any{}
		}
		lines = append(lines, creditLine{
			item:      item,
			name:      firstNonBlankString(crud.Stringify(item["product_name"]), crud.Stringify(item["description"]), fmt.Sprintf("line %d", i+1)),
			isProduct: strings.TrimSpace(crud.Stringify(item["product_id"])) != "",
			quantity:  math.Max(0, conv.ToFloat64(item["quantity"])),
			unitPrice: math.Max(0, conv.ToFloat64(item["unit_price"])),
			net:       creditLineNet(item, d),
		})
	}
	type pool struct {
		net       int64
		qty       float64
		restocked float64
	}
	pools := map[string]*pool{}
	for _, note := range notes {
		for _, entry := range conv.ExtractItems(note["items"]) {
			item, _ := entry.(map[string]any)
			if item == nil {
				continue
			}
			key := creditLineKey(item)
			net := creditLineNet(item, d)
			qty := math.Max(0, conv.ToFloat64(item["quantity"]))
			var restocked float64
			if conv.ToBool(item["restock"]) {
				restocked = qty
			}
			if index, ok := conv.AsFloat64(item["credited_invoice_line"]); ok && index >= 0 && index < float64(len(lines)) && index == math.Trunc(index) {
				line := &lines[int(index)]
				if creditLineKey(line.item) == key {
					line.creditedNet += net
					line.creditedQty += qty
					line.restockedQty += restocked
					continue
				}
			}
			if pools[key] == nil {
				pools[key] = &pool{}
			}
			pools[key].net += net
			pools[key].qty += qty
			pools[key].restocked += restocked
		}
	}
	for i := range lines {
		line := &lines[i]
		p := pools[creditLineKey(line.item)]
		if p == nil {
			continue
		}
		net := min(line.leftNet(), p.net)
		qty := math.Min(line.leftQty(), p.qty)
		restocked := math.Min(math.Max(0, line.quantity-line.restockedQty), p.restocked)
		line.creditedNet += net
		line.creditedQty += qty
		line.restockedQty += restocked
		p.net -= net
		p.qty -= qty
		p.restocked -= restocked
	}
	return lines
}

// creditLineKey names what a line sold: its product and variant, or its
// description when it has no product.
func creditLineKey(item map[string]any) string {
	if product := strings.TrimSpace(crud.Stringify(item["product_id"])); product != "" {
		return "p:" + product + "|" + strings.TrimSpace(crud.Stringify(conv.FirstNonNil(item["variant_id"], item["product_variant_id"])))
	}
	return "d:" + strings.ToLower(firstNonBlankString(crud.Stringify(item["description"]), crud.Stringify(item["product_name"])))
}

// creditLineNet is a line's quantity times price less its own discount, in
// minor units, as the invoice pricing works it out.
func creditLineNet(item map[string]any, d int) int64 {
	qty, price := conv.ToFloat64(item["quantity"]), conv.ToFloat64(item["unit_price"])
	if !(qty > 0) || !(price >= 0) {
		return 0
	}
	gross := money.Round(qty*price, d)
	discount := math.Max(0, conv.ToFloat64(item["discount"]))
	if strings.EqualFold(strings.TrimSpace(crud.Stringify(item["discount_type"])), "percent") {
		discount = gross * discount / 100
	}
	return max(0, money.ToMinor(money.Round(gross-discount, d), d))
}

// plannedCredit is what the credit note gives back on one invoice line.
type plannedCredit struct {
	line     int
	quantity float64
	amount   int64
	restock  bool
}

const creditQtyEpsilon = 1e-9

// planCreditLines checks the requested lines against what is left of each
// invoice line. No lines asks for all that is left.
func planCreditLines(lines []creditLine, req []CreditNoteLineInput, d int, currency, number string) ([]plannedCredit, error) {
	amount := func(minor int64) string {
		if currency != "" {
			return fmt.Sprintf("%s %.*f", currency, d, money.FromMinor(minor, d))
		}
		return fmt.Sprintf("%.*f", d, money.FromMinor(minor, d))
	}
	if len(req) == 0 {
		var all []plannedCredit
		for i, l := range lines {
			if left := l.leftNet(); left > 0 {
				all = append(all, plannedCredit{line: i, quantity: l.creditableQty(), amount: left})
			}
		}
		if len(all) == 0 {
			return nil, apperr.Validation(number + " is already fully credited")
		}
		return all, nil
	}
	seen := map[int]bool{}
	planned := make([]plannedCredit, 0, len(req))
	for _, r := range req {
		if r.Line < 0 || r.Line >= len(lines) {
			return nil, apperr.Validation(fmt.Sprintf("line %d is not on %s; reload the invoice and try again", r.Line+1, number))
		}
		if seen[r.Line] {
			return nil, apperr.Validation(fmt.Sprintf("line %d is listed twice; credit each line once", r.Line+1))
		}
		seen[r.Line] = true
		l := lines[r.Line]
		if !(r.Quantity > 0) || math.IsInf(r.Quantity, 0) {
			return nil, apperr.Validation("enter a quantity greater than zero for " + l.name)
		}
		if r.Quantity > l.creditableQty()+creditQtyEpsilon {
			if l.creditedQty > creditQtyEpsilon {
				return nil, apperr.Validation(fmt.Sprintf("only %s of %s is left to credit; lower the quantity", formatQty(l.creditableQty()), l.name))
			}
			return nil, apperr.Validation(fmt.Sprintf("%s sold %s of %s; credit at most that", number, formatQty(l.quantity), l.name))
		}
		if r.Restock && !l.isProduct {
			return nil, apperr.Validation(l.name + " is not a product, so it cannot go back to stock")
		}
		if r.Restock && r.Quantity > l.quantity-l.restockedQty+creditQtyEpsilon {
			return nil, apperr.Validation(fmt.Sprintf("only %s of %s is left to put back in stock", formatQty(math.Max(0, l.quantity-l.restockedQty)), l.name))
		}
		left := l.leftNet()
		if left <= 0 {
			return nil, apperr.Validation(l.name + " is already fully credited; leave it out")
		}
		// The amount is held to what is left of the line, not to what the
		// quantity comes to at its price: after a price reduction on part of
		// the line, the quantity left carries more than that.
		var want int64
		if r.Amount == nil {
			want = defaultCreditAmount(l, r.Quantity, d)
		} else {
			if !(*r.Amount > 0) || math.IsInf(*r.Amount, 0) {
				return nil, apperr.Validation("enter an amount greater than zero for " + l.name)
			}
			want = money.ToMinor(*r.Amount, d)
		}
		if want <= 0 {
			return nil, apperr.Validation("enter an amount greater than zero for " + l.name)
		}
		if want > left {
			return nil, apperr.Validation(fmt.Sprintf("only %s is left to credit on %s; lower the amount", amount(left), l.name))
		}
		planned = append(planned, plannedCredit{line: r.Line, quantity: r.Quantity, amount: want, restock: r.Restock})
	}
	return planned, nil
}

// defaultCreditAmount is a quantity's share of the line at the price it was
// sold for. Crediting all the quantity left takes all that is left, so part
// credits of a line add up to it exactly and one note credits what a price
// reduction on part of the line left (web creditNote.ts defaultAmount).
func defaultCreditAmount(l creditLine, qty float64, d int) int64 {
	left := l.leftNet()
	gross := l.grossOf(qty, d)
	if l.quantity <= 0 {
		return min(left, gross)
	}
	if leftQty := l.leftQty(); leftQty > creditQtyEpsilon {
		if qty >= leftQty-creditQtyEpsilon {
			return left
		}
		share := money.ToMinor(money.Round(money.FromMinor(l.net, d)*qty/l.quantity, d), d)
		return min(share, left, gross)
	}
	// Earlier notes used up the quantity but not the amount (a price
	// allowance): what is left is spread over the whole quantity.
	if qty >= l.quantity-creditQtyEpsilon {
		return min(left, gross)
	}
	share := money.ToMinor(money.Round(money.FromMinor(left, d)*qty/l.quantity, d), d)
	return min(share, left, gross)
}

// grossOf is what qty of the line comes to at its unit price, before its
// own discount.
func (l creditLine) grossOf(qty float64, d int) int64 {
	return money.ToMinor(money.Round(qty*l.unitPrice, d), d)
}

// creditUnitPrice is the unit price a credit note line of qty gives back
// amount (minor units) at: the invoice's, less a discount, or, when amount
// is more than qty comes to at it (what a price reduction on part of the
// line left), the lowest price in minor units that comes to amount, so the
// note keeps the quantity it credits.
func (l creditLine) creditUnitPrice(qty float64, amount int64, d int) float64 {
	if amount <= l.grossOf(qty, d) {
		return l.unitPrice
	}
	unit := int64(math.Ceil(float64(amount)/qty - 1e-6))
	for money.ToMinor(money.Round(qty*money.FromMinor(unit, d), d), d) < amount {
		unit++
	}
	return money.FromMinor(unit, d)
}

// creditNoteDiscount is the credit note's part of the invoice's own discount:
// in proportion to the lines it credits, and the rest of it on the note that
// credits the last of the invoice.
func creditNoteDiscount(invoiceDiscount int64, lines []creditLine, planned []plannedCredit, notes []map[string]any, d int) int64 {
	if invoiceDiscount <= 0 {
		return 0
	}
	var prior int64
	for _, note := range notes {
		prior += money.ToMinor(conv.ToFloat64(note["discount"]), d)
	}
	left := invoiceDiscount - prior
	if left <= 0 {
		return 0
	}
	var invoiceNet, this int64
	for _, l := range lines {
		invoiceNet += l.net
	}
	taken := map[int]int64{}
	for _, p := range planned {
		this += p.amount
		taken[p.line] += p.amount
	}
	if invoiceNet <= 0 || this <= 0 {
		return 0
	}
	share := left
	for i, l := range lines {
		if l.leftNet()-taken[i] > 0 {
			share = int64(math.Round(float64(invoiceDiscount) * float64(this) / float64(invoiceNet)))
			break
		}
	}
	return max(0, min(share, left, this))
}

// creditNotePayload is the credit note the invoice service issues: the
// invoice's customer and currency, each credited line at its invoice price
// less what is not given back (creditUnitPrice), naming the invoice line so
// it carries that line's tax, and its share of the invoice discount.
func creditNotePayload(invoice map[string]any, lines []creditLine, planned []plannedCredit, notes []map[string]any, d int, reason string) map[string]any {
	items := make([]map[string]any, 0, len(planned))
	for _, p := range planned {
		l := lines[p.line]
		unit := l.creditUnitPrice(p.quantity, p.amount, d)
		item := map[string]any{"quantity": p.quantity, "unit_price": unit, "credited_invoice_line": p.line}
		for _, key := range []string{"product_id", "product_name", "description", "sku", "unit_of_measure"} {
			if v := strings.TrimSpace(crud.Stringify(l.item[key])); v != "" {
				item[key] = v
			}
		}
		if variant := strings.TrimSpace(crud.Stringify(conv.FirstNonNil(l.item["variant_id"], l.item["product_variant_id"]))); variant != "" {
			item["variant_id"] = variant
		}
		if off := money.ToMinor(money.Round(p.quantity*unit, d), d) - p.amount; off > 0 {
			item["discount"] = money.FromMinor(off, d)
		}
		if p.restock {
			item["restock"] = true
			if warehouse := strings.TrimSpace(crud.Stringify(l.item["warehouse_id"])); warehouse != "" {
				item["warehouse_id"] = warehouse
			}
		}
		items = append(items, item)
	}
	payload := map[string]any{
		"invoice_type":        invoicekind.TypeCreditNote,
		"status":              "sent",
		"credited_invoice_id": crud.Stringify(invoice["id"]),
		"customer_id":         invoice["customer_id"],
		"items":               items,
		"notes":               reason,
	}
	for _, key := range []string{"customer_name", "customer_email", "customer_phone", "customer_address", "currency", "warehouse_id"} {
		if v := strings.TrimSpace(crud.Stringify(invoice[key])); v != "" {
			payload[key] = v
		}
	}
	if number := strings.TrimSpace(crud.Stringify(invoice["invoice_number"])); number != "" {
		payload["reference"] = number
	}
	invoiceDiscount := money.ToMinor(conv.ToFloat64(invoice["discount"]), d)
	if share := creditNoteDiscount(invoiceDiscount, lines, planned, notes, d); share > 0 {
		payload["discount"] = money.FromMinor(share, d)
	}
	return payload
}

func formatQty(q float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", q), "0"), ".")
}

func firstNonBlankString(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
