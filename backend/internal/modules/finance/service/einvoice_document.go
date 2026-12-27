package service

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/einvoice"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/itemcode"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
)

func (s *DefaultService) customerOf(ctx context.Context, invoice map[string]any) (map[string]any, error) {
	id := strings.TrimSpace(crud.Stringify(invoice["customer_id"]))
	if id == "" {
		return nil, nil
	}
	return hookRow(s.Repo().Get(ctx, "Customer", id))
}

// einvoiceOf reads an invoice into what its electronic form says: the document
// as it was issued, and the company, the customer and the products as they are
// now, as its PDF does.
func (s *DefaultService) einvoiceOf(ctx context.Context, invoice map[string]any) (*einvoice.Document, error) {
	companyID := crud.Stringify(invoice["company_id"])
	company, err := s.Repo().Get(ctx, "Company", companyID)
	if err != nil {
		return nil, err
	}
	customer, err := s.customerOf(ctx, invoice)
	if err != nil {
		return nil, err
	}
	currency := normalizeCurrencyCode(firstNonBlank(conv.AsString(invoice["currency"]), conv.AsString(company["currency"])))
	d := money.Decimals(currency)
	field := fieldsOf(invoice)
	doc := &einvoice.Document{
		Credit: invoicekind.Classify(crud.Stringify(invoice["invoice_type"])) == invoicekind.SalesCredit,
		ID:     crud.Stringify(invoice["id"]), Number: field("invoice_number"), Issued: s.documentDay(ctx, companyID, invoice), Currency: currency, Decimals: d,
		Note: field("notes"), Reference: field("reference"), Terms: salessettings.PaymentTermsLabel(field("payment_terms")),
		Seller: sellerOf(company), Buyer: buyerOf(invoice, customer), BuyerExempt: conv.ToBool(customer["tax_exempt"]),
		Tax: money.ToMinor(conv.ToFloat64(invoice["tax"]), d), Total: money.ToMinor(conv.ToFloat64(invoice["total"]), d),
	}
	if due := conv.ToTime(invoice["due_at"]); !due.IsZero() && !doc.Credit {
		doc.Due = companyday.OfDocument(due, companyday.LocationNamed(conv.AsString(company["timezone"])))
	}
	if credited := crud.Stringify(invoice["credited_invoice_id"]); doc.Credit && credited != "" {
		original, err := hookRow(s.Repo().Get(ctx, "Invoice", credited))
		if err != nil {
			return nil, err
		}
		if original != nil {
			doc.CreditsNumber, doc.CreditsIssued = crud.Stringify(original["invoice_number"]), s.documentDay(ctx, companyID, original)
		}
	}
	products, err := s.productsOf(ctx, invoice)
	if err != nil {
		return nil, err
	}
	var asked []float64
	priced := false
	for _, raw := range conv.ExtractItems(invoice["items"]) {
		item, ok := raw.(map[string]any)
		if !ok {
			return nil, apperr.Validation("items must be a list of lines")
		}
		line, ask, till := einvoiceLine(item, products[crud.Stringify(item["product_id"])], d)
		doc.Lines, asked = append(doc.Lines, line), append(asked, ask)
		priced = priced || !till
	}
	// A till's lines already hold their part of the sale's discount.
	if discount := money.ToMinor(conv.ToFloat64(invoice["discount"]), d); priced && discount > 0 {
		doc.Discount = discount
		for i, after := range docpricing.DiscountedNets(asked, discount, d) {
			doc.Lines[i].Share = money.ToMinor(asked[i], d) - money.ToMinor(after, d)
		}
	}
	for i := range doc.Lines {
		if line := &doc.Lines[i]; line.Taxes == nil {
			if rate, ok := plainRate(line.Net-line.Share, line.Tax); ok {
				line.Taxes = []einvoice.Tax{{Rate: rate, Amount: line.Tax}}
			}
		}
	}
	return doc, nil
}

func fieldsOf(row map[string]any) func(string) string {
	return func(key string) string { return strings.TrimSpace(conv.AsString(row[key])) }
}

func (s *DefaultService) documentDay(ctx context.Context, companyID string, invoice map[string]any) time.Time {
	return parseJournalDate(s.invoiceDay(ctx, companyID, invoice))
}

func sellerOf(company map[string]any) einvoice.Party {
	field := fieldsOf(company)
	return einvoice.Party{
		Name: field("name"), LegalName: field("legal_name"), TaxID: field("tax_id"), RegistrationID: field("registration_number"),
		Street: oneLine(field("address")), City: field("city"), PostalCode: field("postal_code"), State: field("state"), Country: field("country"),
		Phone: field("phone"), Email: field("email"),
	}
}

// buyerOf leaves out how to reach the customer: the file goes further than the
// invoice does.
func buyerOf(invoice, customer map[string]any) einvoice.Party {
	onInvoice, known := fieldsOf(invoice), fieldsOf(customer)
	p := einvoice.Party{
		Name: firstNonBlank(onInvoice("customer_name"), known("full_name")), TaxID: known("tax_id"),
		Street: oneLine(onInvoice("customer_address")), City: firstNonBlank(known("billing_city"), known("shipping_city")),
		PostalCode: known("postal_code"), Country: firstNonBlank(known("billing_country"), known("country"), known("shipping_country")),
	}
	if p.Street == "" {
		p.Street, p.Street2 = oneLine(firstNonBlank(known("billing_address"), known("address"))), known("address_line_2")
	}
	return p
}

func oneLine(text string) string {
	return strings.Join(strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }), ", ")
}

func (s *DefaultService) productsOf(ctx context.Context, invoice map[string]any) (map[string]map[string]any, error) {
	var ids []any
	for _, raw := range conv.ExtractItems(invoice["items"]) {
		if item, ok := raw.(map[string]any); ok {
			if id := crud.Stringify(item["product_id"]); id != "" && !slices.Contains(ids, any(id)) {
				ids = append(ids, id)
			}
		}
	}
	out := make(map[string]map[string]any, len(ids))
	if s.catalog == nil {
		return out, nil
	}
	for part := range slices.Chunk(ids, pagination.InternalScanBatch) {
		rows, _, err := s.catalog.ListProductRecords(ctx, map[string]any{
			"id": map[string]any{"$in": part}, "include_archived": true, "__skip_total": true,
		}, int32(len(part)), 0) //nolint:gosec // a chunk of InternalScanBatch
		if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[crud.Stringify(row["id"])] = row
		}
	}
	return out, nil
}

// einvoiceLine reads a stored line. asked is what it takes its part of the
// document's discount by: the line before that discount, with its tax when the
// price holds it. till marks a line a till wrote, which is stored after every
// discount of its sale.
func einvoiceLine(item, product map[string]any, d int) (line einvoice.Line, asked float64, till bool) {
	field, known := fieldsOf(item), fieldsOf(product)
	name := firstNonBlank(field("product_name"), field("item_name"), field("name"), field("description"), known("name"))
	line = einvoice.Line{
		Name: oneLine(name), SKU: firstNonBlank(field("sku"), known("sku")), Barcode: known("barcode"),
		Code: known(itemcode.FieldCode), CodeList: known(itemcode.FieldList), Origin: known("country_of_origin"),
		Exempt:   strings.EqualFold(known("tax_category"), "exempt"),
		Quantity: conv.ToFloat64(conv.FirstNonNil(item["quantity"], item["qty"])), Unit: field("unit_of_measure"),
		UnitPrice: conv.ToFloat64(conv.FirstNonNil(item["unit_price"], item["price"])),
	}
	if description := field("description"); description != name {
		line.Description = description
	}
	if packed := conv.ToFloat64(item[packs.FieldQuantity]); packed > 0 && item[packs.FieldPrice] != nil {
		line.Quantity, line.UnitPrice = packed, conv.ToFloat64(item[packs.FieldPrice])
	}
	tax := conv.ToFloat64(conv.FirstNonNil(item["tax_amount"], item["tax_total"]))
	line.Tax = money.ToMinor(tax, d)
	line.Taxes = splitTaxes(item, d)
	// A till keeps the rate as the line's tax_rate.
	if rate := conv.ToFloat64(conv.FirstNonNil(item["charged_rate"], item["tax_rate"])); line.Taxes == nil && rate > 0 && line.Tax > 0 {
		line.Taxes = []einvoice.Tax{{Rate: rate, Amount: line.Tax}}
	}

	if till = item["line_total"] != nil && item["discount_total"] != nil && item["subtotal"] == nil; till {
		line.Net = money.ToMinor(conv.ToFloat64(item["line_total"]), d)
		line.Discount = money.ToMinor(conv.ToFloat64(item["discount_total"]), d)
		line.Gross, line.UnitPrice = line.Net+line.Discount, 0
		return line, 0, true
	}
	gross := packs.Amount(line.Quantity, line.UnitPrice)
	discount := conv.ToFloat64(conv.FirstNonNil(item["discount"], item["discount_total"], item["discount_amount"]))
	if strings.HasPrefix(strings.ToLower(field("discount_type")), "percent") {
		discount = gross * discount / 100
	}
	asked = math.Max(0, money.Round(money.Round(gross, d)-money.Round(discount, d), d))
	net := asked
	if stored := conv.FirstNonNil(item["subtotal"], item["line_total"], item["total"]); stored != nil {
		net = conv.ToFloat64(stored)
	}
	line.Net = money.ToMinor(net, d)
	if line.Net == money.ToMinor(asked, d) {
		// The price is before tax, so the line's own discount is too.
		line.Gross = money.ToMinor(gross, d)
		line.Discount = line.Gross - line.Net
		return line, asked, false
	}
	line.Gross, line.UnitPrice = line.Net, 0
	return line, money.Round(net+tax, d), false
}

// splitTaxes is how each rule taxed a stored line. A till names the parts
// differently.
func splitTaxes(item map[string]any, d int) []einvoice.Tax {
	var out []einvoice.Tax
	for _, raw := range conv.ExtractItems(item["taxes"]) {
		rule, _ := raw.(map[string]any)
		amount := money.ToMinor(conv.ToFloat64(conv.FirstNonNil(rule["amount"], rule["tax_amount"])), d)
		if amount == 0 {
			continue
		}
		out = append(out, einvoice.Tax{
			Name: strings.TrimSpace(conv.AsString(conv.FirstNonNil(rule["name"], rule["tax_name"]))),
			Rate: conv.ToFloat64(conv.FirstNonNil(rule["rate"], rule["tax_rate"])), Amount: amount,
		})
	}
	return out
}

// plainRate is the rate a tax was charged at, for a line from before the split
// over rules was kept: the one with at most one decimal that gives this tax on
// this amount. When a rate next to it gives it too, it is not known.
func plainRate(base, tax int64) (float64, bool) {
	if base <= 0 || tax <= 0 {
		return 0, false
	}
	gives := func(tenths float64) bool { return int64(math.Round(float64(base)*tenths/1000)) == tax }
	tenths := math.Round(float64(tax) / float64(base) * 1000)
	if !gives(tenths) || gives(tenths-1) || gives(tenths+1) {
		return 0, false
	}
	return tenths / 10, true
}
