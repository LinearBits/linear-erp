// Package itemunits answers which units a product can be bought, received,
// counted and sold in besides its own, and how many of its own unit each
// holds: its packs, its variant's packs, and the units of measure of the same
// kind (a product kept in kg can be entered in g). Stock is always kept in the
// product's own unit; documents convert at their edge (packs.Packs).
package itemunits

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/catalogrow"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Item is a product, or one of its variants.
type Item struct {
	ProductID string `json:"product_id"`
	VariantID string `json:"product_variant_id,omitempty"`
}

// Unit is one unit an item can be entered in: Size of the item's own unit.
type Unit struct {
	Name string  `json:"name"`
	Size float64 `json:"units"`
	// Pack is true for a pack of the product, false for a unit of measure.
	Pack    bool   `json:"pack,omitempty"`
	Barcode string `json:"barcode,omitempty"`
	short   string
}

// Units are an item's own unit and the others it can be entered in.
type Units struct {
	Item
	Unit  string `json:"unit"`
	Units []Unit `json:"units"`
}

// Find is the unit of that name, in any case; a unit of measure also answers
// to its abbreviation.
func (u Units) Find(name string) (Unit, bool) {
	name = strings.TrimSpace(name)
	for _, unit := range u.Units {
		if strings.EqualFold(unit.Name, name) || (unit.short != "" && strings.EqualFold(unit.short, name)) {
			return unit, true
		}
	}
	return Unit{}, false
}

const pageSize int32 = 500

// Load reads the units of each item. An item that is not in the catalog is
// left out.
func Load(ctx context.Context, port plugincaps.CRUDPort, items []Item) (map[Item]Units, error) {
	var productIDs, variantIDs []string
	for _, item := range items {
		if item.ProductID != "" && !slices.Contains(productIDs, item.ProductID) {
			productIDs = append(productIDs, item.ProductID)
		}
		if item.VariantID != "" && !slices.Contains(variantIDs, item.VariantID) {
			variantIDs = append(variantIDs, item.VariantID)
		}
	}
	products, err := byID(ctx, port, "Product", productIDs)
	if err != nil {
		return nil, err
	}
	variants, err := byID(ctx, port, "ProductVariant", variantIDs)
	if err != nil {
		return nil, err
	}
	var measures []map[string]any
	if len(products) > 0 {
		if measures, err = listAll(ctx, port, "UnitOfMeasure", map[string]any{}); err != nil {
			return nil, err
		}
	}
	out := make(map[Item]Units, len(items))
	for _, item := range items {
		product := products[item.ProductID]
		if product == nil {
			continue
		}
		variant := variants[item.VariantID]
		if variant != nil && conv.AsString(variant["product_id"]) != item.ProductID {
			variant = nil
		}
		own := strings.TrimSpace(conv.AsString(product["unit_of_measure"]))
		units := Units{Item: item, Unit: own, Units: []Unit{}}
		for _, pack := range catalogrow.Packs(product, variant) {
			units.Units = append(units.Units, Unit{Name: pack.Name, Size: pack.Units, Pack: true, Barcode: pack.Barcode})
		}
		for _, unit := range sameKind(measures, cmp.Or(own, pieceUnit)) {
			if _, taken := units.Find(unit.Name); !taken {
				units.Units = append(units.Units, unit)
			}
		}
		out[item] = units
	}
	return out, nil
}

// pieceUnit is the unit of a product that does not name one.
const pieceUnit = "unit"

// Resolve completes packs entered in a unit of the item: the unit's name as
// the catalog writes it and, when the line does not carry one, its size. A
// size on the line stands: it is what the line was bought or sold at, or the
// supplier's own pack.
func Resolve(ctx context.Context, port plugincaps.CRUDPort, item Item, p packs.Packs) (packs.Packs, error) {
	if !p.Used() {
		return packs.Packs{}, nil
	}
	if p.Size == 0 {
		loaded, err := Load(ctx, port, []Item{item})
		if err != nil {
			return packs.Packs{}, err
		}
		if p, err = complete(loaded, item, p); err != nil {
			return packs.Packs{}, err
		}
	}
	return p, p.Check()
}

// complete gives packs without a size the item's unit of that name.
func complete(loaded map[Item]Units, item Item, p packs.Packs) (packs.Packs, error) {
	if p.Unit == "" {
		return packs.Packs{}, apperr.Validation("name the pack the quantity is counted in").WithDetails(map[string]any{"field": packs.FieldUnit})
	}
	units, known := loaded[item]
	if !known {
		return packs.Packs{}, apperr.Validation("the product of a line in packs was not found")
	}
	unit, ok := units.Find(p.Unit)
	if !ok {
		return packs.Packs{}, apperr.Validation("this product does not come in " + p.Unit + "; add it to the product's packs, or enter the quantity in " + ownUnit(units.Unit)).
			WithDetails(map[string]any{"field": packs.FieldUnit})
	}
	p.Unit, p.Size = unit.Name, unit.Size
	return p, nil
}

func ownUnit(name string) string {
	if name == "" {
		return "its own unit"
	}
	return name
}

// sameKind is every other active unit that measures what own does, sized in
// own. Units of another kind never convert, so they are not offered.
func sameKind(measures []map[string]any, own string) []Unit {
	var ownRow map[string]any
	for _, row := range measures {
		if usable(row) && (strings.EqualFold(conv.AsString(row["abbreviation"]), own) || strings.EqualFold(conv.AsString(row["name"]), own)) {
			ownRow = row
			break
		}
	}
	if ownRow == nil {
		return nil
	}
	base, ownFactor := baseOf(ownRow)
	if !ownFactor.IsPositive() {
		return nil
	}
	var out []Unit
	for _, row := range measures {
		rowBase, factor := baseOf(row)
		if !usable(row) || rowBase != base || !factor.IsPositive() || conv.AsString(row["id"]) == conv.AsString(ownRow["id"]) {
			continue
		}
		size := factor.DivRound(ownFactor, packs.SizeDecimals)
		if !size.IsPositive() {
			continue
		}
		out = append(out, Unit{
			Name: strings.TrimSpace(conv.AsString(row["name"])), short: strings.TrimSpace(conv.AsString(row["abbreviation"])),
			Size: size.InexactFloat64(),
		})
	}
	slices.SortStableFunc(out, func(a, b Unit) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func usable(row map[string]any) bool {
	active := row["is_active"]
	return (active == nil || conv.ToBool(active)) && !conv.ToBool(row["archived"]) && row["deleted_at"] == nil
}

// baseOf is the unit a unit of measure is counted in, and how many of it one
// holds.
func baseOf(row map[string]any) (string, decimal.Decimal) {
	base := strings.TrimSpace(conv.AsString(row["base_unit_id"]))
	if base == "" {
		return conv.AsString(row["id"]), decimal.NewFromInt(1)
	}
	return base, decimal.NewFromFloat(conv.ToFloat64(row["conversion_factor"]))
}

func byID(ctx context.Context, port plugincaps.CRUDPort, entity string, ids []string) (map[string]map[string]any, error) {
	out := make(map[string]map[string]any, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := listAll(ctx, port, entity, map[string]any{"id": map[string]any{"$in": ids}})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[conv.AsString(row["id"])] = row
	}
	return out, nil
}

func listAll(ctx context.Context, port plugincaps.CRUDPort, entity string, filters map[string]any) ([]map[string]any, error) {
	filters["__skip_total"] = true
	var out []map[string]any
	for offset := int32(0); ; offset += pageSize {
		page, err := port.ListData(ctx, entity, filters, pageSize, offset)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if int32(len(page)) < pageSize {
			return out, nil
		}
	}
}
