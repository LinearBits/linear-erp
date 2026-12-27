package service

import (
	"math"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

// Three-way matching holds a supplier's bill against what was ordered and
// what was received before it is paid: the bill's quantities against the
// goods receipt's, and its prices against the purchase order's. A goods
// receipt leaves a draft bill at the order's prices for the received
// quantities; accounts payable then edits that draft to say what the
// supplier's invoice says. Where the two differ by more than the company
// tolerates, the bill is an exception for a person to settle.

// Verdicts of a bill's match, mildest first.
const (
	MatchOK            = "matched"
	MatchPrice         = "price"
	MatchQuantity      = "quantity"
	MatchPriceQuantity = "price_and_quantity"
	// MatchNoReceipt: the bill is linked to no goods receipt, so there is
	// nothing to hold it against.
	MatchNoReceipt = "no_receipt"
)

// Issues of one matched line.
const (
	IssueOverBilled  = "over_billed"  // billed more than was received
	IssueUnderBilled = "under_billed" // billed less than was received
	IssuePriceAbove  = "price_above"  // billed above the ordered price
	IssuePriceBelow  = "price_below"  // billed below the ordered price
	IssueNotReceived = "not_received" // on the bill, not on the receipt
	IssueNotBilled   = "not_billed"   // on the receipt, not on the bill
)

// MatchTolerance is how far a bill may differ before it is an exception:
// PricePercent of the ordered unit price either way, and QuantityPercent of
// the received quantity over it. A bill for less than was received is noted
// but is no exception: the rest can still be billed.
type MatchTolerance struct {
	PricePercent    float64 `json:"price_percent"`
	QuantityPercent float64 `json:"quantity_percent"`
}

// priceSlack is the least difference in a line's value that counts: below it
// two prices are the same price written with different rounding. It is held
// against the line, not the unit price: 0.004 a unit is rounding on one box
// and a real rise on a hundred thousand.
const priceSlack = 0.005

// quantitySlack is the same for quantities.
const quantitySlack = 0.0005

// MatchBillLine is one line of a supplier bill: the quantity billed and the
// unit price after the line's discount.
type MatchBillLine struct {
	ProductID   string
	VariantID   string
	Description string
	Quantity    float64
	UnitPrice   float64
}

// MatchReceiptLine is one line of a goods receipt: the quantity received at
// the purchase order's net unit price, and the quantity that order line
// ordered (0 for a receipt without an order).
type MatchReceiptLine struct {
	ProductID   string
	VariantID   string
	Description string
	Quantity    float64
	UnitPrice   float64
	Ordered     float64
}

// LineMatch is one product of a bill held against its receipt.
type LineMatch struct {
	ProductID   string  `json:"product_id,omitempty"`
	Description string  `json:"description"`
	Ordered     float64 `json:"ordered"`
	Received    float64 `json:"received"`
	Billed      float64 `json:"billed"`
	// OrderedPrice and BilledPrice are unit prices in the bill's currency.
	OrderedPrice float64 `json:"ordered_price"`
	BilledPrice  float64 `json:"billed_price"`
	// Variance is what the bill charges for this line beyond the received
	// quantity at the ordered price (negative when it charges less).
	Variance float64  `json:"variance"`
	Issues   []string `json:"issues"`
	// Exception is false for a line within tolerance and for one that is
	// only billed short.
	Exception bool `json:"exception"`
}

// LinesMatch is a bill's lines held against a receipt's.
type LinesMatch struct {
	Verdict string      `json:"verdict"`
	Lines   []LineMatch `json:"lines"`
	// Billed is the bill's lines in total, Expected the received quantities
	// at the ordered prices, Variance the difference.
	Billed   float64 `json:"billed"`
	Expected float64 `json:"expected"`
	Variance float64 `json:"variance"`
}

func matchKey(productID, variantID, description string) string {
	if id := strings.TrimSpace(productID); id != "" {
		return "p:" + id + "|" + strings.TrimSpace(variantID)
	}
	return "d:" + strings.Join(strings.Fields(strings.ToLower(description)), " ")
}

type matchSide struct {
	productID, description string
	quantity, amount       float64
	ordered                float64
	// unit is the unit price of the side's last line: its price when no
	// quantity is left to average over (a receipt other bills used up).
	unit float64
	seen bool
}

func (s matchSide) price() float64 {
	if s.quantity == 0 {
		return s.unit
	}
	return s.amount / s.quantity
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

// LessBilled takes what other bills on the same receipt already charge for
// off the receipt's lines, product by product, so that a bill is held
// against what is still unbilled: a receipt of ten billed in full once
// leaves nothing for a second bill. No line goes below zero.
func LessBilled(receipt []MatchReceiptLine, billed []MatchBillLine) []MatchReceiptLine {
	taken := map[string]float64{}
	for _, line := range billed {
		if line.Quantity > 0 {
			taken[matchKey(line.ProductID, line.VariantID, line.Description)] += line.Quantity
		}
	}
	if len(taken) == 0 {
		return receipt
	}
	out := make([]MatchReceiptLine, len(receipt))
	for i, line := range receipt {
		key := matchKey(line.ProductID, line.VariantID, line.Description)
		used := math.Min(taken[key], math.Max(0, line.Quantity))
		taken[key] -= used
		line.Quantity -= used
		out[i] = line
	}
	return out
}

// MatchLines holds a bill's lines against a receipt's, product by product. A
// product on several lines of either document is taken as one line at its
// average price. Lines pair by product and variant; a line without a product
// pairs by its description. Amounts are rounded to the bill currency's decimals.
func MatchLines(bill []MatchBillLine, receipt []MatchReceiptLine, tolerance MatchTolerance, decimals int) LinesMatch {
	billed := map[string]*matchSide{}
	received := map[string]*matchSide{}
	var order []string
	known := map[string]bool{}
	side := func(sides map[string]*matchSide, key, productID, description string) *matchSide {
		if !known[key] {
			known[key] = true
			order = append(order, key)
		}
		if sides[key] == nil {
			sides[key] = &matchSide{productID: strings.TrimSpace(productID), description: strings.TrimSpace(description)}
		}
		return sides[key]
	}
	for _, line := range receipt {
		key := matchKey(line.ProductID, line.VariantID, line.Description)
		s := side(received, key, line.ProductID, line.Description)
		s.seen = true
		s.quantity += line.Quantity
		s.amount += line.Quantity * line.UnitPrice
		s.ordered += line.Ordered
		s.unit = line.UnitPrice
	}
	for _, line := range bill {
		key := matchKey(line.ProductID, line.VariantID, line.Description)
		s := side(billed, key, line.ProductID, line.Description)
		s.seen = true
		s.quantity += line.Quantity
		s.amount += line.Quantity * line.UnitPrice
	}

	out := LinesMatch{Lines: make([]LineMatch, 0, len(order))}
	priceOff, quantityOff := false, false
	for _, key := range order {
		b, r := billed[key], received[key]
		if b == nil {
			b = &matchSide{}
		}
		if r == nil {
			r = &matchSide{}
		}
		line := LineMatch{
			ProductID: firstNonEmpty(r.productID, b.productID), Description: firstNonEmpty(r.description, b.description),
			Ordered: round4(r.ordered), Received: round4(r.quantity), Billed: round4(b.quantity),
			OrderedPrice: round4(r.price()), BilledPrice: round4(b.price()),
			Issues: []string{},
		}
		expected := r.quantity * r.price()
		line.Variance = money.Round(b.amount-expected, decimals)
		out.Billed += b.amount
		out.Expected += expected

		switch {
		case !r.seen:
			line.Issues = append(line.Issues, IssueNotReceived)
			line.Exception, quantityOff = true, true
		case !b.seen:
			line.Issues = append(line.Issues, IssueNotBilled)
		default:
			over := b.quantity - r.quantity
			allowed := math.Abs(r.quantity)*tolerance.QuantityPercent/100 + quantitySlack
			switch {
			case over > allowed:
				line.Issues = append(line.Issues, IssueOverBilled)
				line.Exception, quantityOff = true, true
			case over < -quantitySlack:
				line.Issues = append(line.Issues, IssueUnderBilled)
			}
			units := math.Abs(b.quantity)
			gap := (b.price() - r.price()) * units
			slack := math.Abs(r.price())*units*tolerance.PricePercent/100 + priceSlack
			switch {
			case gap > slack:
				line.Issues = append(line.Issues, IssuePriceAbove)
				line.Exception, priceOff = true, true
			case gap < -slack:
				line.Issues = append(line.Issues, IssuePriceBelow)
				line.Exception, priceOff = true, true
			}
		}
		out.Lines = append(out.Lines, line)
	}
	// The lines that need a decision first, then the heaviest.
	sort.SliceStable(out.Lines, func(i, j int) bool {
		a, b := out.Lines[i], out.Lines[j]
		if a.Exception != b.Exception {
			return a.Exception
		}
		return math.Abs(a.Variance) > math.Abs(b.Variance)
	})
	out.Billed, out.Expected = money.Round(out.Billed, decimals), money.Round(out.Expected, decimals)
	out.Variance = money.Round(out.Billed-out.Expected, decimals)
	switch {
	case priceOff && quantityOff:
		out.Verdict = MatchPriceQuantity
	case priceOff:
		out.Verdict = MatchPrice
	case quantityOff:
		out.Verdict = MatchQuantity
	default:
		out.Verdict = MatchOK
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
