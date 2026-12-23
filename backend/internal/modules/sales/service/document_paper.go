package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// paperKind is what differs between the sales documents that are sent and
// downloaded.
type paperKind struct {
	entity, permission, title, numberField      string
	dateFields                                  []string
	dueField, dueLabel, discountField, taxField string
}

var paperKinds = map[string]paperKind{
	"quotation": {
		entityQuotation, "quotation", "Quotation", "quotation_number",
		[]string{"created_at"}, "valid_until", "Valid until", "discount_amount", "tax_amount",
	},
	"sales_order": {
		entitySalesOrder, "salesorder", "Sales order", "order_number",
		[]string{"order_date", "ordered_at", "created_at"}, "delivery_date", "Delivery", "discount_amount", "tax_amount",
	},
	"invoice": {
		"Invoice", "invoice", "Invoice", "invoice_number",
		[]string{"invoice_date", "issued_at", "created_at"}, "due_at", "Due", "discount", "tax",
	},
}

// document is the name requests call the kind by.
func (k paperKind) document() string {
	for name, kind := range paperKinds {
		if kind.entity == k.entity {
			return name
		}
	}
	return ""
}

const creditNoteTitle = "Credit note"

// paper is a sales document as it is drawn, and what was settled of it since,
// which its email says and its PDF does not: the PDF is the document as issued.
type paper struct {
	*documents.Document
	settled []documents.Total
	logoURL string
	// attachXML: its email carries the electronic form too.
	attachXML bool
}

// paperOf draws the document's lines and totals as stored (the server priced
// and taxed them), in its own currency's decimals.
func (s *DefaultService) paperOf(ctx context.Context, doc paperKind, row map[string]any) (*paper, error) {
	companyID := conv.AsString(row["company_id"])
	company, err := s.Repo().Get(ctx, "Company", companyID)
	if err != nil {
		return nil, err
	}
	var customer map[string]any
	if customerID := strings.TrimSpace(conv.AsString(row["customer_id"])); customerID != "" {
		if customer, err = s.Repo().Get(ctx, "Customer", customerID); err != nil && !apperr.IsNotFound(err) {
			return nil, err
		}
	}
	currency := firstNonBlankString(conv.AsString(row["currency"]), conv.AsString(company["currency"]))
	pricing, err := docpricing.CompanyPricing(ctx, s.Repo(), companyID, currency)
	if err != nil {
		return nil, err
	}
	amount := func(v float64) string { return documents.Amount(currency, v, pricing.Decimals) }
	loc := companyday.LocationNamed(conv.AsString(company["timezone"]))
	text := func(field string) string { return strings.TrimSpace(conv.AsString(row[field])) }
	credit := doc.entity == "Invoice" && text("invoice_type") == "credit_note"

	out := &paper{logoURL: conv.AsString(company["logo_url"]), Document: &documents.Document{
		Title: doc.title, Number: text(doc.numberField), Mark: paperMark(text("status")), Seller: documents.SellerParty(company),
	}}
	billTo, reference, notes := "Bill to", "Reference", "Notes"
	if credit {
		out.Title, billTo, reference, notes = creditNoteTitle, "Credit to", "Credits invoice", "Reason"
	}
	out.Parties = []documents.Party{documents.CustomerParty(billTo, row, customer)}
	for _, field := range doc.dateFields {
		if day := documents.Day(row[field], loc); day != "" {
			out.Facts = append(out.Facts, documents.Fact{Label: "Date", Value: day})
			break
		}
	}
	if !credit {
		out.addFact(doc.dueLabel, documents.Day(row[doc.dueField], loc))
	}
	out.addFact(reference, text("reference"))
	out.addFact("Payment terms", salessettings.PaymentTermsLabel(text("payment_terms")))

	lines, err := paperLines(row["items"], saleRowPricesIncludeTax(row))
	if err != nil {
		return nil, err
	}
	out.Lines = linesTable(lines, amount)
	out.Totals = documentTotals(row, doc, lines, amount, pricing.Decimals)
	if doc.entity != "Invoice" {
		if asked, percent := askedDeposit(row, pricing.Decimals); asked > 0 {
			label := "Deposit asked"
			if percent > 0 {
				label += " (" + strconv.FormatFloat(percent, 'f', -1, 64) + "%)"
			}
			out.Totals = append(out.Totals, documents.Total{Label: label, Amount: amount(asked)})
		}
	}
	if doc.entity == "Invoice" && !credit {
		out.settled = []documents.Total{
			{Label: "Paid", Amount: amount(conv.ToFloat64(row["amount_paid"]))},
			{Label: "Balance due", Amount: amount(conv.ToFloat64(row["balance_due"])), Strong: true},
		}
	}
	out.addSection(notes, text("notes"))
	out.addSection("Terms", strings.TrimSpace(text("terms")+"\n"+text("terms_and_conditions")))
	if doc.entity == "Invoice" {
		settings, err := salessettings.Load(ctx, s.Repo(), companyID)
		if err != nil {
			return nil, err
		}
		out.Footer, out.attachXML = settings.InvoiceFooter, settings.EInvoiceAttach && !conv.ToBool(row["is_opening"])
		if settings.InvoiceQR {
			out.QR = invoiceQR(company, row, pricing.Decimals)
		}
	}
	return out, nil
}

func (p *paper) addFact(label, value string) {
	if value != "" {
		p.Facts = append(p.Facts, documents.Fact{Label: label, Value: value})
	}
}

func (p *paper) addSection(title, text string) {
	if text != "" {
		p.Sections = append(p.Sections, documents.Section{Title: title, Text: text})
	}
}

func paperMark(status string) string {
	switch strings.ToLower(status) {
	case "draft":
		return "Draft"
	case "cancelled":
		return "Cancelled"
	case "voided":
		return "Voided"
	}
	return ""
}

// paperLine is a stored line of a document. Lines priced here carry subtotal
// and tax_amount, a till invoice's carry line_total, discount_total and
// tax_total, and lines from before either only a quantity and a price.
type paperLine struct {
	Name, Detail, Discount, Unit string
	Quantity, UnitPrice, Net     float64
	tax                          float64
	discountAmount               float64
	taxes                        []docpricing.RuleTax
}

func paperLines(raw any, tillPricesIncludeTax bool) ([]paperLine, error) {
	if raw == nil {
		return nil, nil
	}
	items := conv.ExtractItems(raw)
	if items == nil {
		return nil, apperr.Validation("items must be a list of lines")
	}
	out := make([]paperLine, 0, len(items))
	for i, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			return nil, apperr.Validation("items must be a list of lines")
		}
		text := func(fields ...string) string {
			for _, field := range fields {
				if v := strings.TrimSpace(conv.AsString(item[field])); v != "" {
					return v
				}
			}
			return ""
		}
		number := func(fields ...string) (float64, bool) {
			for _, field := range fields {
				if v, ok := conv.AsFloat64(item[field]); ok && item[field] != nil {
					return v, true
				}
			}
			return 0, false
		}
		l := paperLine{Name: text("product_name", "item_name", "name", "description"), Unit: text("unit_of_measure")}
		if l.Name == "" {
			l.Name = fmt.Sprintf("Line %d", i+1)
		}
		details := []string{text("sku")}
		if description := text("description"); description != l.Name {
			details = append(details, description)
		}
		l.Detail = joinPresent(append(details, pickedUnits(item)...))
		l.Quantity, _ = number("quantity", "qty")
		l.UnitPrice, _ = number("unit_price", "price")
		if conv.ToFloat64(item[packs.FieldQuantity]) > 0 {
			l.Quantity, l.Unit, l.UnitPrice = packs.Printed(item)
		}
		l.tax, _ = number("tax_amount", "tax_total")
		if item["line_total"] != nil && item["discount_total"] != nil && item["subtotal"] == nil {
			l.listTillLine(item, tillPricesIncludeTax)
			out = append(out, l)
			continue
		}
		gross := packs.Amount(l.Quantity, l.UnitPrice)
		if discount, _ := number("discount", "discount_total", "discount_amount"); discount > 0 {
			l.discountAmount = discount
			if strings.HasPrefix(strings.ToLower(text("discount_type")), "percent") {
				l.Discount, l.discountAmount = strconv.FormatFloat(discount, 'f', -1, 64)+"%", gross*discount/100
			}
		}
		if net, ok := number("subtotal", "line_total", "total"); ok && net > 0 {
			l.Net = net
		} else {
			l.Net = math.Max(0, gross-l.discountAmount)
		}
		if item["taxes"] != nil {
			// A line without a readable split only loses the tax's name.
			_ = conv.ToStruct(item["taxes"], &l.taxes)
		}
		out = append(out, l)
	}
	return out, nil
}

// listTillLine gives a till sale's line the price that was asked. It is stored
// as paid, after its share of every discount of the sale and before tax; the
// document takes the discount off once, under the lines.
func (l *paperLine) listTillLine(item map[string]any, pricesIncludeTax bool) {
	l.Net = conv.ToFloat64(item["line_total"]) + conv.ToFloat64(item["discount_total"])
	asked := l.Net
	if pricesIncludeTax {
		asked += conv.ToFloat64(item["tax_total"])
	}
	if l.Quantity > 0 {
		l.UnitPrice = asked / l.Quantity
	}
	var taxes []types.SaleLineTax
	_ = conv.ToStruct(item["taxes"], &taxes)
	for _, t := range taxes {
		l.taxes = append(l.taxes, docpricing.RuleTax{RuleID: t.RuleID, Name: t.Name, Rate: t.Rate, Amount: t.Amount})
	}
}

// pickedUnits names the serial numbers and batches the line handed over.
func pickedUnits(item map[string]any) []string {
	var out []string
	if serials := conv.AsStringList(item["serial_numbers"]); len(serials) > 0 {
		out = append(out, "Serial "+strings.Join(serials, ", "))
	}
	var batches []string
	for _, raw := range conv.ExtractItems(item["batches"]) {
		batch, _ := raw.(map[string]any)
		if number := strings.TrimSpace(conv.AsString(batch["batch_number"])); number != "" {
			batches = append(batches, number+" × "+documents.Quantity(conv.ToFloat64(batch["quantity"]), ""))
		}
	}
	if len(batches) > 0 {
		out = append(out, "Batch "+strings.Join(batches, ", "))
	}
	return out
}

func joinPresent(parts []string) string {
	kept := parts[:0:0]
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, " · ")
}

// taxInPrice reports that the line's price already holds its tax while its
// amount is before tax: price times quantity then is not the amount.
func (l paperLine) taxInPrice() bool {
	return l.tax >= 0.01 && math.Abs(packs.Amount(l.Quantity, l.UnitPrice)-l.discountAmount-l.Net-l.tax) < 0.02
}

func linesTable(lines []paperLine, amount func(float64) string) documents.Table {
	discounted := false
	price, amountTitle := "Price", "Amount"
	for _, l := range lines {
		discounted = discounted || l.discountAmount > 0
		if l.taxInPrice() {
			price, amountTitle = "Price incl. tax", "Before tax"
		}
	}
	t := documents.Table{
		Columns: []documents.Column{{Title: "Item"}, {Title: "Qty", Number: true}, {Title: price, Number: true}},
		Empty:   "No lines on this document.",
	}
	if discounted {
		t.Columns = append(t.Columns, documents.Column{Title: "Discount", Number: true})
	}
	t.Columns = append(t.Columns, documents.Column{Title: amountTitle, Number: true})
	for _, l := range lines {
		cells := []documents.Cell{{Text: l.Name, Detail: l.Detail}, {Text: documents.Quantity(l.Quantity, l.Unit)}, {Text: amount(l.UnitPrice)}}
		if discounted {
			discount := l.Discount
			if discount == "" && l.discountAmount > 0 {
				discount = amount(l.discountAmount)
			}
			cells = append(cells, documents.Cell{Text: discount})
		}
		t.Rows = append(t.Rows, documents.Row{Cells: append(cells, documents.Cell{Text: amount(l.Net)})})
	}
	return t
}

// documentTotals are the sums that lead to the stored total. The subtotal is
// what the lines come to before the document's discount (some rows store it
// after), so each line of the sums adds up.
func documentTotals(row map[string]any, doc paperKind, lines []paperLine, amount func(float64) string, decimals int) []documents.Total {
	total, tax := conv.ToFloat64(row["total"]), conv.ToFloat64(row[doc.taxField])
	discount := math.Max(conv.ToFloat64(row[doc.discountField]), 0)
	out := []documents.Total{{Label: "Subtotal", Amount: amount(total - tax + discount)}}
	if discount > 0 {
		out = append(out, documents.Total{Label: "Discount", Amount: "-" + amount(discount)})
	}
	out = append(out, taxTotals(lines, tax, amount, decimals)...)
	return append(out, documents.Total{Label: "Total", Amount: amount(total), Strong: true})
}

// taxTotals is a line for each tax rate the document's lines were charged, when
// their split comes to the document's tax, else the tax in one line.
func taxTotals(lines []paperLine, tax float64, amount func(float64) string, decimals int) []documents.Total {
	type charged struct {
		label string
		minor int64
	}
	var rates []charged
	var sum int64
	for _, l := range lines {
		for _, t := range l.taxes {
			rate := strconv.FormatFloat(t.Rate, 'f', -1, 64) + "%"
			label := strings.TrimSpace(t.Name)
			if label == "" {
				label = "Tax"
			}
			if !strings.Contains(label, rate) {
				label += " " + rate
			}
			minor := money.ToMinor(t.Amount, decimals)
			sum += minor
			at := 0
			for at < len(rates) && rates[at].label != label {
				at++
			}
			if at == len(rates) {
				rates = append(rates, charged{label: label})
			}
			rates[at].minor += minor
		}
	}
	if len(rates) == 0 || sum != money.ToMinor(tax, decimals) {
		return []documents.Total{{Label: "Tax", Amount: amount(tax)}}
	}
	out := make([]documents.Total, len(rates))
	for i, r := range rates {
		out[i] = documents.Total{Label: r.label, Amount: amount(money.FromMinor(r.minor, decimals))}
	}
	return out
}

// DocumentPDFRequest names a document to download as a PDF: a quotation, a
// sales order, an invoice or credit note ("invoice"), or a customer's statement
// ("statement", ID the customer, over PeriodFrom..PeriodTo).
type DocumentPDFRequest struct {
	Document   string `json:"document"`
	ID         string `json:"id"`
	PeriodFrom string `json:"period_from,omitempty"`
	PeriodTo   string `json:"period_to,omitempty"`
}

// GetSalesDocumentPDF draws a sales document the caller may see. An invoice or
// credit note that was emailed is the copy the customer was sent.
func (s *DefaultService) GetSalesDocumentPDF(ctx context.Context, req DocumentPDFRequest) (*documents.File, error) {
	if strings.TrimSpace(req.Document) == "statement" {
		if err := s.auth.CheckPermission(ctx, "invoice", plugincaps.ActionView); err != nil {
			return nil, err
		}
		st, err := s.customerStatement(ctx, CustomerStatementRequest{CustomerID: strings.TrimSpace(req.ID), From: req.PeriodFrom, To: req.PeriodTo})
		if err != nil {
			return nil, err
		}
		doc, err := s.statementPaper(ctx, st, true)
		if err != nil {
			return nil, err
		}
		return doc.File()
	}
	doc, ok := paperKinds[strings.TrimSpace(req.Document)]
	if !ok {
		return nil, apperr.Validation("document must be quotation, sales_order, invoice or statement")
	}
	row, err := s.records.Open(ctx, doc.entity, req.ID)
	if err != nil {
		return nil, err
	}
	if err := s.checkReadsPaper(ctx, doc, row); err != nil {
		return nil, err
	}
	if err := checkSalesDocument(doc, row); err != nil {
		return nil, err
	}
	p, err := s.paperOf(ctx, doc, row)
	if err != nil {
		return nil, err
	}
	return s.paperFile(ctx, doc, row, p)
}

// checkReadsPaper refuses the document to a caller whose roles hide something it
// prints, of the record itself or of the customer it is for; alsoPrinted are
// customer fields that go out with it beyond its own.
func (s *DefaultService) checkReadsPaper(ctx context.Context, doc paperKind, row map[string]any, alsoPrinted ...string) error {
	shown := s.records.ShowsAll(ctx, doc.entity, row)
	if customerID := strings.TrimSpace(conv.AsString(row["customer_id"])); shown && customerID != "" {
		customer, err := s.Repo().Get(ctx, "Customer", customerID)
		if err != nil && !apperr.IsNotFound(err) {
			return err
		}
		shown = s.records.ShowsFields(ctx, "Customer", customer, slices.Concat(documents.CustomerFields, alsoPrinted))
	}
	if !shown {
		return apperr.Forbidden("Your role does not show everything on this document, so you cannot download it or send it to an address of your own.")
	}
	return nil
}

// paperFile is the document's PDF: the copy its customer was sent, else p. It
// reads the file storage, so it is not called while a row is locked.
func (s *DefaultService) paperFile(ctx context.Context, doc paperKind, row map[string]any, p *paper) (*documents.File, error) {
	if sent, err := s.sentCopy(ctx, doc, row); sent != nil || err != nil {
		return sent, err
	}
	return s.drawPaper(ctx, p)
}

func (s *DefaultService) drawPaper(ctx context.Context, p *paper) (*documents.File, error) {
	p.Logo = s.logos.Of(ctx, tenant.FromContext(ctx).TenantID, p.logoURL)
	return p.File()
}

// checkSalesDocument refuses a supplier's bill, which is not ours to send.
func checkSalesDocument(doc paperKind, row map[string]any) error {
	if doc.entity != "Invoice" {
		return nil
	}
	switch conv.AsString(row["invoice_type"]) {
	case "sales", "credit_note":
		return nil
	}
	return apperr.Validation("only a customer invoice or credit note can be sent or downloaded")
}

// sentCopy is the PDF the customer was emailed, or nil: none was sent, or the
// document was called off since and is drawn as it stands.
func (s *DefaultService) sentCopy(ctx context.Context, doc paperKind, row map[string]any) (*documents.File, error) {
	if doc.entity != "Invoice" || paperMark(conv.AsString(row["status"])) != "" {
		return nil, nil
	}
	files, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.AttachmentsCapability)
	if err != nil || !ok {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	kept, content, err := files.IssuedDocument(ctx, scope.TenantID, scope.CompanyID, doc.entity, conv.AsString(row["id"]))
	if err != nil || kept == nil {
		return nil, err
	}
	return &documents.File{Name: kept.FileName, ContentType: kept.ContentType, Content: content}, nil
}

// keepSentInvoice keeps the copy the customer was sent, so later downloads give
// the same one. The mail has gone: a copy that cannot be kept is logged.
func (s *DefaultService) keepSentInvoice(ctx context.Context, invoiceID string, pdf *documents.File) {
	files, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.AttachmentsCapability)
	if err == nil && ok {
		scope := tenant.FromContext(ctx)
		_, err = files.KeepIssuedDocument(ctx, plugincaps.IssuedDocument{
			TenantID: scope.TenantID, CompanyID: scope.CompanyID, EntityType: "Invoice", EntityID: invoiceID,
			FileName: pdf.Name, ContentType: pdf.ContentType, Content: pdf.Content,
		})
	}
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "sales.document.keep_copy_failed",
			slog.String("invoice_id", invoiceID), logging.ErrorAttr(err))
	}
}

// statementPaper draws a customer's statement. For a reader of the company it
// leaves out what their roles hide of the customer.
func (s *DefaultService) statementPaper(ctx context.Context, st *plugincaps.FinanceCustomerStatement, forReader bool) (*documents.Document, error) {
	companyID := tenant.FromContext(ctx).CompanyID
	company, err := s.Repo().Get(ctx, "Company", companyID)
	if err != nil {
		return nil, err
	}
	customer, err := s.Repo().Get(ctx, "Customer", st.CustomerID)
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if forReader && customer != nil {
		customer = s.records.Readable(ctx, "Customer", customer)
	}
	d := statementDocument(st, company, customer)
	d.Logo = s.logos.Of(ctx, tenant.FromContext(ctx).TenantID, conv.AsString(company["logo_url"]))
	return d, nil
}

func statementDocument(st *plugincaps.FinanceCustomerStatement, company, customer map[string]any) *documents.Document {
	balance := func(v float64) string { return documents.Amount(st.Currency, v, st.Decimals) }
	moved := func(v float64) string {
		if v == 0 {
			return ""
		}
		return balance(v)
	}
	day := func(v string) string { return documents.Day(v, time.UTC) }
	number := func(title string) documents.Column { return documents.Column{Title: title, Number: true} }
	d := &documents.Document{
		Title:   "Statement of account",
		Seller:  documents.SellerParty(company),
		Parties: []documents.Party{documents.CustomerParty("To", map[string]any{"customer_name": st.CustomerName}, customer)},
		Facts:   []documents.Fact{{Label: "Period", Value: day(st.From) + " to " + day(st.To)}},
		Lines:   documents.Table{Columns: []documents.Column{{Title: "Date"}, {Title: "Details"}, number("Charges"), number("Credits"), number("Balance")}},
	}
	row := func(date, details, due, debit, credit, after string, strong bool) {
		d.Lines.Rows = append(d.Lines.Rows, documents.Row{Strong: strong, Cells: []documents.Cell{
			{Text: date}, {Text: details, Detail: due}, {Text: debit}, {Text: credit}, {Text: after},
		}})
	}
	row(day(st.From), "Balance brought forward", "", "", "", balance(st.OpeningBalance), false)
	for _, l := range st.Lines {
		due := ""
		if l.DueDate != "" {
			due = "Due " + day(l.DueDate)
		}
		row(day(l.Date), strings.TrimSpace(l.Description+" "+l.Number), due, moved(l.Debit), moved(l.Credit), balance(l.Balance), false)
	}
	row("", "Balance due", "", "", "", balance(st.ClosingBalance), true)
	d.After = []documents.Table{{
		Columns: []documents.Column{number("Current"), number("1-30 days"), number("31-60 days"), number("61-90 days"), number("Over 90 days")},
		Rows: []documents.Row{{Cells: []documents.Cell{
			{Text: balance(st.Aging.Current)}, {Text: balance(st.Aging.Days1To30)}, {Text: balance(st.Aging.Days31To60)},
			{Text: balance(st.Aging.Days61To90)}, {Text: balance(st.Aging.Over90)},
		}}},
	}}
	return d
}
