// Package orderbilling is how a sales order is billed by one or more
// invoices: each invoice line bills part of one order line at the order's
// price and discount, and no order line is billed beyond what was ordered.
// Sales builds an order's invoices with it and finance checks them with it
// when they are issued.
package orderbilling

import (
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/apperr"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
)

// LineField is the invoice line field naming the order line it bills (the
// line's position on the order, from 0).
const LineField = "sales_order_line"

// quantityEpsilon absorbs float noise in quantities stored as numeric(19,4).
const quantityEpsilon = 0.00005

// Line is an order line, or an invoice line billing one.
type Line struct {
	ProductID   string
	VariantID   string
	Description string
	Quantity    float64
	UnitPrice   float64
	// Discount is an amount off the line, or a percent of it when Percent.
	Discount float64
	Percent  bool
	// InPacks is a line whose unit price is a pack's divided, unrounded.
	InPacks bool
	// OrderLine is the order line an invoice line names, or -1.
	OrderLine int
	// Deliveries is what an issued invoice line bills of goods the order's
	// deliveries had already sent (BillDelivered).
	Deliveries []DeliveredPart
}

func (l Line) gross(quantity float64, decimals int) float64 {
	amount := quantity * l.UnitPrice
	if l.InPacks {
		amount = round(amount, 8)
	}
	return money.Round(amount, decimals)
}

// ParseLines reads document items.
func ParseLines(items any) ([]Line, error) {
	raw := conv.ExtractItems(items)
	out := make([]Line, 0, len(raw))
	for _, item := range raw {
		row, ok := item.(map[string]any)
		if !ok {
			return nil, apperr.Validation("items must be a list of lines")
		}
		line := Line{
			ProductID:   strings.TrimSpace(conv.AsString(row["product_id"])),
			VariantID:   strings.TrimSpace(conv.AsString(conv.FirstNonNil(row["variant_id"], row["product_variant_id"]))),
			Description: strings.TrimSpace(conv.AsString(conv.FirstNonNil(row["description"], row["product_name"]))),
			Quantity:    conv.ToFloat64(row["quantity"]),
			UnitPrice:   conv.ToFloat64(row["unit_price"]),
			Discount:    conv.ToFloat64(row["discount"]),
			Percent:     strings.EqualFold(strings.TrimSpace(conv.AsString(row["discount_type"])), "percent"),
			InPacks:     conv.ToFloat64(row[packs.FieldQuantity]) > 0,
			OrderLine:   -1,
		}
		if raw, set := row[LineField]; set && raw != nil {
			idx, ok := conv.AsFloat64(raw)
			if !ok || idx < 0 || idx != math.Trunc(idx) {
				return nil, apperr.Validation(LineField + " must be the position of a line on the sales order")
			}
			line.OrderLine = int(idx)
		}
		if line.Discount == 0 {
			line.Percent = false
		}
		var err error
		if line.Deliveries, err = LineDeliveries(row); err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	return out, nil
}

// Name is how a line is named in a message.
func (l Line) Name(i int) string {
	if l.Description != "" {
		return fmt.Sprintf("line %d (%s)", i+1, l.Description)
	}
	return fmt.Sprintf("line %d", i+1)
}

// sameItem: the invoice line is the order line's item at its price.
func (l Line) sameItem(inv Line) bool {
	if l.ProductID != inv.ProductID || l.VariantID != inv.VariantID {
		return false
	}
	if l.ProductID == "" && !strings.EqualFold(l.Description, inv.Description) {
		return false
	}
	return round(l.UnitPrice, 4) == round(inv.UnitPrice, 4)
}

// DiscountFor is the line discount quantity units of the order line carry: the
// same percent, or the amount prorated by quantity.
func (l Line) DiscountFor(quantity float64) float64 {
	if l.Percent || l.Quantity == 0 {
		return l.Discount
	}
	if math.Abs(quantity-l.Quantity) < quantityEpsilon {
		return l.Discount
	}
	return round(l.Discount*quantity/l.Quantity, 4)
}

// NetFor is quantity units at the order line's price after its discount,
// before the order discount.
func (l Line) NetFor(quantity float64, decimals int) float64 {
	gross := l.gross(quantity, decimals)
	discount := l.DiscountFor(quantity)
	if l.Percent {
		discount = gross * l.Discount / 100
	}
	return money.Round(gross-math.Max(0, discount), decimals)
}

// Net is the line as invoiced, after its own discount.
func (l Line) Net(decimals int) float64 {
	gross := l.gross(l.Quantity, decimals)
	discount := l.Discount
	if l.Percent {
		discount = gross * l.Discount / 100
	}
	return money.Round(gross-math.Max(0, discount), decimals)
}

// billsAt reports whether inv bills order line o at its terms.
func billsAt(o, inv Line) bool {
	if !o.sameItem(inv) || o.Percent != inv.Percent && (o.Discount != 0 || inv.Discount != 0) {
		return false
	}
	return round(inv.Discount, 4) == round(o.DiscountFor(inv.Quantity), 4)
}

// Allocate assigns each invoice line to the order line it bills, within what
// is still open (remaining, by order line). A line naming its order line must
// bill that line; one that does not takes the first matching line with enough
// open. It returns the order line of each invoice line and what is open after
// the invoice.
func Allocate(order []Line, remaining []float64, invoice []Line) ([]int, []float64, error) {
	open := append([]float64(nil), remaining...)
	assigned := make([]int, len(invoice))
	for i, inv := range invoice {
		if inv.Quantity <= 0 {
			return nil, nil, apperr.Validation(inv.Name(i) + " needs a quantity above zero")
		}
		pick := -1
		if inv.OrderLine >= 0 {
			if inv.OrderLine >= len(order) || !billsAt(order[inv.OrderLine], inv) {
				return nil, nil, apperr.Validation(inv.Name(i) + " does not bill its sales order line at the order's price and discount")
			}
			pick = inv.OrderLine
		} else {
			for j, o := range order {
				if billsAt(o, inv) && open[j]+quantityEpsilon >= inv.Quantity {
					pick = j
					break
				}
			}
			if pick < 0 {
				for j, o := range order {
					if billsAt(o, inv) {
						pick = j
						break
					}
				}
			}
			if pick < 0 {
				return nil, nil, apperr.Validation(inv.Name(i) + " is not on the sales order at the order's price and discount; change the sales order instead, or raise the invoice without it")
			}
		}
		if inv.Quantity > open[pick]+quantityEpsilon {
			return nil, nil, apperr.Validation(fmt.Sprintf("%s bills %s, but only %s of that sales order line is left to invoice",
				inv.Name(i), formatQuantity(inv.Quantity), formatQuantity(math.Max(open[pick], 0))))
		}
		open[pick] -= inv.Quantity
		assigned[i] = pick
	}
	return assigned, open, nil
}

// Remaining is what of each order line the given invoices (already issued)
// leave to invoice. An invoice that cannot be placed on the order counts
// against nothing.
func Remaining(order []Line, invoices [][]Line) []float64 {
	open := make([]float64, len(order))
	for i, o := range order {
		open[i] = o.Quantity
	}
	for _, inv := range invoices {
		for _, line := range inv {
			pick := line.OrderLine
			if pick < 0 || pick >= len(order) {
				pick = -1
				for j, o := range order {
					if o.sameItem(line) && open[j] > quantityEpsilon {
						pick = j
						break
					}
				}
			}
			if pick >= 0 {
				open[pick] -= line.Quantity
			}
		}
	}
	for i := range open {
		if math.Abs(open[i]) < quantityEpsilon {
			open[i] = 0
		}
	}
	return open
}

// InvoicedField is how much of an order line its issued invoices bill, kept on
// the order's line when one is issued or voided.
const InvoicedField = "invoiced_quantity"

// ToShip is how much of an order line (a row of the order's items) still has
// to leave stock: what no delivery sent and no invoice shipped.
func ToShip(item map[string]any) float64 {
	return positive(conv.ToFloat64(item["quantity"]) - LeftStock(item))
}

// Closes reports whether nothing is left open.
func Closes(open []float64) bool {
	for _, q := range open {
		if q > quantityEpsilon {
			return false
		}
	}
	return true
}

// HeaderDiscount is the share of the order discount an invoice carries: the
// rest of it (orderDiscount less what earlier invoices carried) when the
// invoice leaves nothing open, else orderDiscount × invoiceNet / orderNet.
func HeaderDiscount(orderDiscount, orderNet, invoiceNet, billedDiscount float64, closes bool, decimals int) float64 {
	if orderDiscount <= 0 {
		return 0
	}
	if closes {
		return math.Max(0, money.Round(orderDiscount-billedDiscount, decimals))
	}
	if orderNet <= 0 {
		return 0
	}
	return money.Round(orderDiscount*invoiceNet/orderNet, decimals)
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

func formatQuantity(q float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", q), "0"), ".")
}
