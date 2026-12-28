package einvoice

import (
	"bytes"
	"encoding/xml"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/itemcode"
)

const (
	nsInvoice = "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
	//nolint:gosec // G101: OASIS UBL XML namespace URI, not credentials.
	nsCreditNote = "urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"
	nsAggregate  = "urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
	nsBasic      = "urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"
)

// UN/CEFACT codes.
const (
	typeInvoice    = "380"
	typeCreditNote = "381"
	reasonDiscount = "95"
	schemeGTIN     = "0160"
)

// element is one XML element. It holds text or children.
type element struct {
	name     string
	attrs    []xml.Attr
	text     string
	children []*element
}

func (e *element) attr(name, value string) *element {
	e.attrs = append(e.attrs, xml.Attr{Name: xml.Name{Local: name}, Value: value})
	return e
}

// add puts a text element in e, or nothing when there is no text.
func (e *element) add(name, text string) *element {
	child := &element{name: "cbc:" + name, text: strings.TrimSpace(text)}
	if child.text != "" {
		e.children = append(e.children, child)
	}
	return child
}

// group puts an element with children in e. One that stays empty is not
// written.
func (e *element) group(name string) *element {
	child := &element{name: "cac:" + name}
	e.children = append(e.children, child)
	return child
}

func (e *element) empty() bool {
	if e.text != "" {
		return false
	}
	for _, child := range e.children {
		if !child.empty() {
			return false
		}
	}
	return true
}

func (e *element) write(out *bytes.Buffer, depth int) {
	indent := strings.Repeat("  ", depth)
	out.WriteString(indent + "<" + e.name)
	for _, a := range e.attrs {
		out.WriteString(" " + a.Name.Local + `="`)
		escape(out, a.Value)
		out.WriteString(`"`)
	}
	out.WriteString(">")
	if e.text != "" {
		escape(out, e.text)
	} else {
		out.WriteString("\n")
		for _, child := range e.children {
			if !child.empty() {
				child.write(out, depth+1)
			}
		}
		out.WriteString(indent)
	}
	out.WriteString("</" + e.name + ">\n")
}

func escape(out *bytes.Buffer, text string) {
	// A bytes.Buffer takes every write.
	_ = xml.EscapeText(out, []byte(text))
}

// UBL writes the document. The same document always gives the same bytes. Check
// says beforehand whether it is complete.
func (d *Document) UBL() []byte {
	root := &element{name: "Invoice"}
	namespace, code := nsInvoice, typeInvoice
	if d.Credit {
		root.name, namespace, code = "CreditNote", nsCreditNote, typeCreditNote
	}
	root.attr("xmlns", namespace).attr("xmlns:cac", nsAggregate).attr("xmlns:cbc", nsBasic)

	root.add("UBLVersionID", "2.1")
	root.add("ID", d.Number)
	root.add("UUID", d.ID)
	root.add("IssueDate", day(d.Issued))
	if d.Credit {
		root.add("CreditNoteTypeCode", code)
	} else {
		root.add("DueDate", day(d.Due))
		root.add("InvoiceTypeCode", code)
	}
	root.add("Note", d.Note)
	root.add("DocumentCurrencyCode", d.Currency)
	if d.Credit && d.CreditsNumber != "" {
		credited := root.group("BillingReference").group("InvoiceDocumentReference")
		credited.add("ID", d.CreditsNumber)
		credited.add("IssueDate", day(d.CreditsIssued))
	} else {
		root.add("BuyerReference", d.Reference)
	}
	main := d.scheme()
	party(root.group("AccountingSupplierParty").group("Party"), d.Seller, main)
	party(root.group("AccountingCustomerParty").group("Party"), d.Buyer, main)
	root.group("PaymentTerms").add("Note", d.Terms)
	d.discounts(root, main)
	for _, total := range d.taxTotals() {
		d.taxTotal(root.group("TaxTotal"), total)
	}
	net, sums := d.net(), root.group("LegalMonetaryTotal")
	d.money(sums, "LineExtensionAmount", net)
	d.money(sums, "TaxExclusiveAmount", net-d.Discount)
	d.money(sums, "TaxInclusiveAmount", net-d.Discount+d.Tax)
	if d.Discount != 0 {
		d.money(sums, "AllowanceTotalAmount", d.Discount)
	}
	d.money(sums, "PayableAmount", d.Total)
	for i, l := range d.Lines {
		d.line(root, i+1, l, main)
	}

	var out bytes.Buffer
	out.WriteString(xml.Header)
	root.write(&out, 0)
	return out.Bytes()
}

func day(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.DateOnly)
}

func (d *Document) money(in *element, name string, minor int64) {
	in.add(name, d.amount(minor)).attr("currencyID", d.Currency)
}

func party(out *element, p Party, scheme string) {
	out.group("PartyName").add("Name", p.Name)
	address := out.group("PostalAddress")
	address.add("StreetName", p.Street)
	address.add("AdditionalStreetName", p.Street2)
	address.add("CityName", p.City)
	address.add("PostalZone", p.PostalCode)
	address.add("CountrySubentity", p.State)
	if code, ok := countryCode(p.Country); ok {
		address.group("Country").add("IdentificationCode", code)
	}
	if p.TaxID != "" {
		taxed := out.group("PartyTaxScheme")
		taxed.add("CompanyID", p.TaxID)
		taxed.group("TaxScheme").add("ID", scheme)
	}
	legal := out.group("PartyLegalEntity")
	legal.add("RegistrationName", p.legal())
	legal.add("CompanyID", p.RegistrationID)
	contact := out.group("Contact")
	contact.add("Telephone", p.Phone)
	contact.add("ElectronicMail", p.Email)
}

func (c category) write(out *element) {
	out.add("ID", c.id)
	if c.id != categoryOutside {
		out.add("Percent", number(c.rate))
	}
}

// scheme closes a tax category.
func (c category) writeScheme(out *element) {
	scheme := out.group("TaxScheme")
	scheme.add("ID", c.scheme)
	scheme.add("Name", c.name)
}

// discounts writes the document's discount once for each way its lines are
// taxed, since it takes its part of the tax off each.
func (d *Document) discounts(root *element, main string) {
	type part struct {
		taxes  []charged
		amount int64
	}
	var parts []part
	for _, l := range d.Lines {
		if l.Share == 0 {
			continue
		}
		taxes := d.taxesOf(l, main)
		i := slices.IndexFunc(parts, func(p part) bool {
			return slices.EqualFunc(p.taxes, taxes, func(a, b charged) bool { return a.category == b.category })
		})
		if i < 0 {
			i, parts = len(parts), append(parts, part{taxes: taxes})
		}
		parts[i].amount += l.Share
	}
	for _, p := range parts {
		out := d.allowance(root, p.amount, 0)
		for _, c := range p.taxes {
			category := out.group("TaxCategory")
			c.write(category)
			c.writeScheme(category)
		}
	}
}

func (d *Document) allowance(in *element, amount, base int64) *element {
	out := in.group("AllowanceCharge")
	out.add("ChargeIndicator", "false")
	out.add("AllowanceChargeReasonCode", reasonDiscount)
	out.add("AllowanceChargeReason", "Discount")
	d.money(out, "Amount", amount)
	if base != 0 {
		d.money(out, "BaseAmount", base)
	}
	return out
}

func (d *Document) taxTotal(out *element, total taxTotal) {
	d.money(out, "TaxAmount", total.amount)
	for _, row := range total.rows {
		sub := out.group("TaxSubtotal")
		d.money(sub, "TaxableAmount", row.base)
		d.money(sub, "TaxAmount", row.amount)
		category := sub.group("TaxCategory")
		row.write(category)
		category.add("TaxExemptionReason", row.reason)
		row.writeScheme(category)
	}
}

func (d *Document) line(root *element, at int, l Line, main string) {
	name, quantity := "InvoiceLine", "InvoicedQuantity"
	if d.Credit {
		name, quantity = "CreditNoteLine", "CreditedQuantity"
	}
	unit, _ := unitCode(l.Unit)
	out := root.group(name)
	out.add("ID", strconv.Itoa(at))
	out.add(quantity, number(l.Quantity)).attr("unitCode", unit)
	d.money(out, "LineExtensionAmount", l.Net)
	if l.Discount != 0 {
		d.allowance(out, l.Discount, l.Gross)
	}
	item := out.group("Item")
	item.add("Description", l.Description)
	item.add("Name", l.Name)
	item.group("SellersItemIdentification").add("ID", l.SKU)
	item.group("StandardItemIdentification").add("ID", gtin(l.Barcode)).attr("schemeID", schemeGTIN)
	if code, ok := countryCode(l.Origin); ok {
		item.group("OriginCountry").add("IdentificationCode", code)
	}
	item.group("CommodityClassification").add("ItemClassificationCode", l.Code).attr("listID", itemcode.ListID(l.CodeList))
	for _, c := range d.taxesOf(l, main) {
		category := item.group("ClassifiedTaxCategory")
		c.write(category)
		c.writeScheme(category)
	}
	price := out.group("Price")
	if amount := l.UnitPrice * l.Quantity * math.Pow10(d.Decimals); l.UnitPrice > 0 && math.Round(amount) == float64(l.Gross) {
		price.add("PriceAmount", number(l.UnitPrice)).attr("currencyID", d.Currency)
		return
	}
	// The price of one does not come to the line exactly: tax was taken out of
	// it, or it was rounded. The price is then that of the whole quantity.
	d.money(price, "PriceAmount", l.Gross)
	price.add("BaseQuantity", number(l.Quantity)).attr("unitCode", unit)
}
