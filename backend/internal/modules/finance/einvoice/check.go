package einvoice

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Where a problem is put right.
const (
	AtCompany  = "company"
	AtCustomer = "customer"
	AtInvoice  = "invoice"
	AtProduct  = "product"
)

// Problem is something an electronic invoice is missing. One that does not
// Block can be sent as it is, but somebody who receives it may ask for it.
type Problem struct {
	At      string `json:"at"`
	Message string `json:"message"`
	Blocks  bool   `json:"blocks"`
}

type problems []Problem

func (p *problems) block(at, format string, args ...any) {
	*p = append(*p, Problem{At: at, Message: fmt.Sprintf(format, args...), Blocks: true})
}

func (p *problems) mention(at, format string, args ...any) {
	*p = append(*p, Problem{At: at, Message: fmt.Sprintf(format, args...)})
}

// Refusal is the blocking problems as one error, or nil when there are none.
func Refusal(found []Problem) error {
	var said []string
	for _, p := range found {
		if p.Blocks {
			said = append(said, strings.TrimSuffix(p.Message, "."))
		}
	}
	if len(said) == 0 {
		return nil
	}
	return apperr.Validation("The electronic invoice cannot be made yet. " + strings.Join(said, ". ") + ".")
}

// Check looks for what is missing or does not add up, before the document is
// made.
func (d *Document) Check() []Problem {
	var out problems
	d.checkSeller(&out)
	d.checkBuyer(&out)
	if d.Number == "" {
		out.block(AtInvoice, "The document has no number")
	}
	if d.Issued.IsZero() {
		out.block(AtInvoice, "The document has no date")
	}
	if len(d.Currency) != 3 {
		out.block(AtInvoice, "The document has no currency")
	}
	if d.Credit && d.CreditsNumber == "" {
		out.mention(AtInvoice, "The credit note does not name the invoice it credits")
	}
	d.checkLines(&out)
	return out
}

func (d *Document) checkSeller(out *problems) {
	if d.Seller.legal() == "" {
		out.block(AtCompany, "Your company has no name")
	}
	if d.Seller.TaxID == "" {
		if d.Tax != 0 {
			out.block(AtCompany, "Your company's tax number is missing, and this document charges tax")
		} else {
			out.mention(AtCompany, "Your company has no tax number, so the document says it is not subject to tax")
		}
	}
	if d.Seller.Street == "" || d.Seller.City == "" {
		out.block(AtCompany, "Your company's street address and city are needed")
	}
	checkCountry(out, AtCompany, "Your company", d.Seller.Country)
}

func (d *Document) checkBuyer(out *problems) {
	if d.Buyer.legal() == "" {
		out.block(AtInvoice, "The document names no customer")
		return
	}
	checkCountry(out, AtCustomer, "The customer", d.Buyer.Country)
	if d.Buyer.Street == "" || d.Buyer.City == "" {
		out.mention(AtCustomer, "The customer's street address or city is missing")
	}
	if d.Buyer.TaxID == "" {
		out.mention(AtCustomer, "The customer's tax number is missing. A business usually needs it on its invoices")
	}
}

func checkCountry(out *problems, at, who, country string) {
	if strings.TrimSpace(country) == "" {
		out.block(at, "%s has no country", who)
	} else if _, ok := countryCode(country); !ok {
		out.block(at, "%s's country, %q, is not a country name or code we know", who, country)
	}
}

func (d *Document) checkLines(out *problems) {
	if len(d.Lines) == 0 {
		out.block(AtInvoice, "The document has no lines")
		return
	}
	var tax int64
	var uncoded int
	var units []string
	for i, l := range d.Lines {
		if l.Name == "" {
			out.block(AtInvoice, "Line %d does not say what was sold", i+1)
		}
		if !(l.Quantity > 0) {
			out.block(AtInvoice, "Line %d has no quantity", i+1)
		}
		var split int64
		for _, t := range l.Taxes {
			split += t.Amount
		}
		if split != l.Tax {
			out.block(AtInvoice, "Line %d does not say at what rate it was taxed", i+1)
		}
		tax += l.Tax
		if l.Code == "" {
			uncoded++
		}
		if _, known := unitCode(l.Unit); !known && !slices.Contains(units, l.Unit) {
			units = append(units, l.Unit)
			out.mention(AtProduct, "The unit %q has no code on electronic invoices, so it is sent as a plain count", l.Unit)
		}
	}
	if d.net()-d.Discount+d.Tax != d.Total || tax != d.Tax {
		out.block(AtInvoice, "The lines, discount and tax do not add up to the total")
	} else {
		d.checkRates(out)
	}
	switch {
	case uncoded == 1 && len(d.Lines) == 1:
		out.mention(AtProduct, "The product has no classification code")
	case uncoded > 0:
		out.mention(AtProduct, "%d of %d lines have a product without a classification code", uncoded, len(d.Lines))
	}
}

// checkRates refuses a tax that is not what its rate comes to.
func (d *Document) checkRates(out *problems) {
	for _, total := range d.taxTotals() {
		for _, row := range total.rows {
			if math.Abs(float64(row.base)*row.rate/100-float64(row.amount)) > float64(row.lines)+1 {
				out.block(AtInvoice, "The tax charged at %s%% is not %s%% of what it was charged on",
					number(row.rate), number(row.rate))
			}
		}
	}
}

func number(rate float64) string { return strconv.FormatFloat(rate, 'f', -1, 64) }
