// Package packs turns a quantity entered in packs ("10 cases of 12") into the
// product's own unit, which is what stock and every document line count in.
//
// A line keeps the pack's name, how many units it held and its price, so
// changing the product's pack later does not change the line, and the line's
// money is packs times the price of a pack: a price per unit rounded first
// would drift.
package packs

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/pkg/apperr"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
)

// The fields a line in packs carries, whatever document it is on.
const (
	FieldUnit     = "unit_of_measure"
	FieldSize     = "units_per_pack"
	FieldQuantity = "pack_quantity"
	FieldPrice    = "pack_price"
)

// SizeDecimals is how finely the units in a pack are kept.
const SizeDecimals = 8

// Packs is a quantity in packs: Quantity of Unit, each holding Size of the
// product's own unit. The zero value is a line that is not in packs.
type Packs struct {
	Unit     string
	Size     float64
	Quantity float64
}

// Used reports whether the line is in packs.
func (p Packs) Used() bool { return p.Quantity != 0 }

// Units is the quantity in the product's own unit, as stock keeps it.
func (p Packs) Units() float64 {
	return money.FromDecimal(decimal.NewFromFloat(p.Quantity).Mul(decimal.NewFromFloat(p.Size)), money.MaxDecimals)
}

// Amount is what the packs cost at price each, unrounded.
func (p Packs) Amount(price float64) float64 {
	return Amount(p.Quantity, price)
}

// Amount multiplies without the noise of binary fractions, so an amount that
// ends on half a cent rounds the way it reads.
func Amount(quantity, price float64) float64 {
	return decimal.NewFromFloat(quantity).Mul(decimal.NewFromFloat(price)).InexactFloat64()
}

// UnitPrice is the price of one of the product's own unit, unrounded.
func (p Packs) UnitPrice(price float64) float64 { return price / p.Size }

// Label names the packs the way a line shows them: "10 Case".
func (p Packs) Label() string {
	return strconv.FormatFloat(p.Quantity, 'f', -1, 64) + " " + p.Unit
}

// Check validates packs whose size is known.
func (p Packs) Check() error {
	switch {
	case strings.TrimSpace(p.Unit) == "":
		return apperr.Validation("name the pack the quantity is counted in").WithDetails(map[string]any{"field": FieldUnit})
	case !(p.Size > 0) || math.IsInf(p.Size, 0) || !validate.NumericFitsScale(p.Size, 10, SizeDecimals):
		return apperr.Validation("a pack must hold more than zero units").WithDetails(map[string]any{"field": FieldSize})
	case !(p.Quantity > 0) || !validate.NumericFitsScale(p.Quantity, 10, money.MaxDecimals):
		return apperr.Validation("the number of packs must be greater than zero, with at most four decimals").WithDetails(map[string]any{"field": FieldQuantity})
	case !validate.NumericFitsScale(p.Units(), 10, money.MaxDecimals):
		return apperr.Validation("the quantity in packs exceeds the supported range").WithDetails(map[string]any{"field": FieldQuantity})
	case p.Units() == 0:
		return apperr.Validation(p.Label() + " is less than stock can count").WithDetails(map[string]any{"field": FieldQuantity})
	}
	return nil
}

// CheckUnits refuses a quantity sent next to packs that they do not add up
// to: the screen showed another pack size than the one the line would keep.
func (p Packs) CheckUnits(sent float64) error {
	if sent == 0 || money.Round(sent, money.MaxDecimals) == p.Units() {
		return nil
	}
	return apperr.Conflict(fmt.Sprintf("%s holds %s, not %s; check the pack and enter the quantity again",
		p.Label(), number(p.Units()), number(sent))).WithDetails(map[string]any{"field": FieldQuantity})
}

// FromLine reads the packs of a line kept as a map. A line without a pack
// quantity is not in packs, whatever unit it names.
func FromLine(line map[string]any) (Packs, error) {
	raw := line[FieldQuantity]
	if raw == nil || raw == "" {
		return Packs{}, nil
	}
	quantity, ok := conv.AsFloat64(raw)
	if !ok || quantity <= 0 {
		return Packs{}, apperr.Validation("the number of packs must be greater than zero").WithDetails(map[string]any{"field": FieldQuantity})
	}
	p := Packs{Unit: strings.TrimSpace(conv.AsString(line[FieldUnit])), Quantity: quantity}
	if raw := line[FieldSize]; raw != nil && raw != "" {
		if p.Size, ok = conv.AsFloat64(raw); !ok || p.Size <= 0 {
			return Packs{}, apperr.Validation("a pack must hold more than zero units").WithDetails(map[string]any{"field": FieldSize})
		}
	}
	return p, nil
}

func number(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// Gross is what a stored line asks before its discount: packs times the price
// of a pack, or quantity times unit price for a line that is not in packs.
func Gross(line map[string]any) float64 {
	if packed := conv.ToFloat64(line[FieldQuantity]); packed > 0 && line[FieldPrice] != nil {
		return math.Max(Amount(packed, conv.ToFloat64(line[FieldPrice])), 0)
	}
	return math.Max(conv.ToFloat64(line["quantity"])*conv.ToFloat64(line["unit_price"]), 0)
}

// Printed is how a line reads on a document: the quantity, the unit and the
// price of one, in packs when it was entered in packs ("10", "Case of 12").
func Printed(line map[string]any) (quantity float64, unit string, price float64) {
	unit = strings.TrimSpace(conv.AsString(line[FieldUnit]))
	packed, size := conv.ToFloat64(line[FieldQuantity]), conv.ToFloat64(line[FieldSize])
	if packed <= 0 || size <= 0 {
		return conv.ToFloat64(line["quantity"]), unit, conv.ToFloat64(line["unit_price"])
	}
	if size > 1 && size == math.Trunc(size) {
		unit += " of " + number(size)
	}
	return packed, unit, conv.ToFloat64(line[FieldPrice])
}

// OwnUnit is the unit a line's quantity counts, "" for a line in packs: its
// unit_of_measure names the pack, and its quantity is in the product's unit.
func OwnUnit(line map[string]any) string {
	if conv.ToFloat64(line[FieldQuantity]) > 0 {
		return ""
	}
	return strings.TrimSpace(conv.AsString(line[FieldUnit]))
}

// Clear takes a line out of packs, leaving its quantity in the product's unit.
func Clear(line map[string]any) {
	line[FieldQuantity], line[FieldSize], line[FieldPrice] = nil, nil, nil
}

// Fields are the packs of a typed document line, next to its unit_of_measure.
type Fields struct {
	UnitsPerPack float64  `json:"units_per_pack,omitempty"`
	PackQuantity float64  `json:"pack_quantity,omitempty"`
	PackPrice    *float64 `json:"pack_price,omitempty"`
}

// Terms are the packs and the price of one, zero for a line not in packs.
func (f Fields) Terms() (quantity, price float64) {
	if f.PackQuantity <= 0 || f.PackPrice == nil {
		return 0, 0
	}
	return f.PackQuantity, *f.PackPrice
}

// Carry puts quantity of line's units on part (a bill of an order line, what
// is left of a bill line, a credit) in the same packs when it is all of them
// or a whole number of them; otherwise part is by the unit and names no pack.
// A line that is not in packs gives part its unit.
func Carry(line, part map[string]any, quantity float64) {
	unit := strings.TrimSpace(conv.AsString(line[FieldUnit]))
	packed, size := conv.ToFloat64(line[FieldQuantity]), conv.ToFloat64(line[FieldSize])
	if packed <= 0 || size <= 0 {
		if unit != "" {
			part[FieldUnit] = unit
		}
		return
	}
	for _, field := range []string{FieldUnit, FieldSize, FieldQuantity, FieldPrice} {
		delete(part, field)
	}
	count := money.Round(quantity/size, money.MaxDecimals)
	p := Packs{Unit: unit, Size: size, Quantity: count}
	if count <= 0 || (count != packed && count != math.Trunc(count)) || p.Units() != money.Round(quantity, money.MaxDecimals) {
		return
	}
	part[FieldUnit], part[FieldSize], part[FieldQuantity] = unit, size, count
	if price := line[FieldPrice]; price != nil {
		part[FieldPrice] = price
	}
}
