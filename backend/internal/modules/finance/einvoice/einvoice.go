// Package einvoice makes the electronic form of an issued invoice or credit
// note: a UBL 2.1 XML file with the seller, the buyer, the lines and the tax in
// fields a program reads. It follows the structure of the UBL standard. What a
// country or a network asks beyond that is a Provider's to check.
package einvoice

import (
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/shopspring/decimal"
)

// Document is an invoice or credit note in what an electronic invoice needs.
// Amounts are in minor units of Currency, before tax unless they say otherwise,
// and positive on a credit note too.
type Document struct {
	Credit               bool
	ID, Number           string
	Issued, Due          time.Time
	Currency             string
	Decimals             int
	Note, Reference      string
	Terms                string
	CreditsNumber        string
	CreditsIssued        time.Time
	Seller, Buyer        Party
	BuyerExempt          bool
	Lines                []Line
	Discount, Tax, Total int64
}

// Party is the seller or the buyer. Country is as it is stored: a name or a
// code.
type Party struct {
	Name, LegalName       string
	TaxID, RegistrationID string
	Street, Street2, City string
	PostalCode, State     string
	Country               string
	Phone, Email          string
}

func (p Party) legal() string {
	if p.LegalName != "" {
		return p.LegalName
	}
	return p.Name
}

// Line is one line. Gross is quantity times price, Net is Gross less the line's
// own Discount, and Share is the line's part of the document's discount.
type Line struct {
	Name, Description string
	SKU, Barcode      string
	Code, CodeList    string
	Origin            string
	Quantity          float64
	Unit              string
	UnitPrice         float64
	Gross, Discount   int64
	Net, Share, Tax   int64
	Taxes             []Tax
	// Exempt marks a product sold free of tax.
	Exempt bool
}

func (l Line) taxable() int64 { return l.Net - l.Share }

// Tax is what one rule charged on a line, at Rate percent.
type Tax struct {
	Name   string
	Rate   float64
	Amount int64
}

// Tax schemes, by their UN/CEFACT 5153 codes.
const (
	schemeVAT   = "VAT"
	schemeGST   = "GST"
	schemeState = "STT"
	schemeOther = "OTH"
)

// Tax categories, by their UN/CEFACT 5305 codes.
const (
	categoryStandard = "S"
	categoryZero     = "Z"
	categoryExempt   = "E"
	categoryOutside  = "O"
)

// category is how a line, or a part of the total, is taxed under one scheme.
type category struct {
	scheme, id string
	rate       float64
	// name is the tax's own, for a scheme that is only "other".
	name, reason string
}

func schemeOf(name string) string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) })
	text := " " + strings.Join(words, " ") + " "
	for _, known := range []struct{ word, scheme string }{
		{" vat ", schemeVAT}, {" value added ", schemeVAT}, {" القيمة المضافة ", schemeVAT},
		{" gst ", schemeGST}, {" goods and services ", schemeGST}, {" sales tax ", schemeState},
	} {
		if strings.Contains(text, known.word) {
			return known.scheme
		}
	}
	return ""
}

// scheme is the document's main tax: the first one a line names, else VAT.
func (d *Document) scheme() string {
	for _, l := range d.Lines {
		for _, t := range l.Taxes {
			if s := schemeOf(t.Name); s != "" {
				return s
			}
		}
	}
	return schemeVAT
}

// charged is one tax of a line under its category, and what it was charged on.
type charged struct {
	category
	base, amount int64
}

// taxesOf are the line's taxes, or the one category that says why it has none.
// A tax whose name says nothing is the document's main one, unless the line has
// that already.
func (d *Document) taxesOf(l Line, main string) []charged {
	if len(l.Taxes) == 0 {
		c := category{scheme: main, id: categoryZero}
		switch {
		case d.Seller.TaxID == "":
			c.id, c.reason = categoryOutside, "Not subject to tax"
		case d.BuyerExempt:
			c.id, c.reason = categoryExempt, "The customer is exempt from tax"
		case l.Exempt:
			c.id, c.reason = categoryExempt, "Exempt from tax"
		}
		return []charged{{category: c, base: l.taxable()}}
	}
	schemes, used := make([]string, len(l.Taxes)), map[string]bool{}
	for i, t := range l.Taxes {
		if known := schemeOf(t.Name); known != "" && !used[known] {
			schemes[i], used[known] = known, true
		}
	}
	out := make([]charged, len(l.Taxes))
	for i, t := range l.Taxes {
		c := category{scheme: schemes[i], id: categoryStandard, rate: t.Rate}
		if c.scheme == "" && !used[main] {
			c.scheme, used[main] = main, true
		}
		if c.scheme == "" {
			c.scheme, c.name = schemeOther, t.Name
		}
		out[i] = charged{category: c, base: l.baseOf(t), amount: t.Amount}
	}
	return out
}

// baseOf is what the tax was charged on: the line, or the line with its other
// taxes for one that is charged on top of them.
func (l Line) baseOf(t Tax) int64 {
	on := l.taxable()
	if near(on, t) {
		return on
	}
	for _, other := range l.Taxes {
		on += other.Amount
	}
	if on -= t.Amount; near(on, t) {
		return on
	}
	return l.taxable()
}

// near allows the minor units a document's tax is off on a line when it is
// rounded once for all of them.
func near(base int64, t Tax) bool {
	return math.Abs(float64(base)*t.Rate/100-float64(t.Amount)) <= 2
}

// subtotal is one row of the tax summary; lines is how many it adds up.
type subtotal struct {
	charged
	lines int
}

// taxTotal is the tax of one scheme.
type taxTotal struct {
	scheme string
	amount int64
	rows   []subtotal
}

// taxTotals sums the lines' taxes by scheme, and by rate within one.
func (d *Document) taxTotals() []taxTotal {
	main := d.scheme()
	var out []taxTotal
	at := map[string]int{}
	for _, l := range d.Lines {
		for _, c := range d.taxesOf(l, main) {
			key := c.scheme + "\x00" + c.name
			i, ok := at[key]
			if !ok {
				i = len(out)
				at[key], out = i, append(out, taxTotal{scheme: c.scheme})
			}
			total := &out[i]
			total.amount += c.amount
			row := 0
			for row < len(total.rows) && total.rows[row].category != c.category {
				row++
			}
			if row == len(total.rows) {
				total.rows = append(total.rows, subtotal{charged: charged{category: c.category}})
			}
			total.rows[row].base += c.base
			total.rows[row].amount += c.amount
			total.rows[row].lines++
		}
	}
	return out
}

func (d *Document) net() int64 {
	var sum int64
	for _, l := range d.Lines {
		sum += l.Net
	}
	return sum
}

func (d *Document) amount(minor int64) string {
	return decimal.New(minor, -int32(d.Decimals)).StringFixed(int32(d.Decimals)) //nolint:gosec // at most money.MaxDecimals
}
