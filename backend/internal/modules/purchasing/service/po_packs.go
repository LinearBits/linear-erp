package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/itemunits"
)

// A line ordered in packs keeps the pack (packs.Packs) and its price; the
// quantity and unit price every other reader uses are derived from them.

// packLine derives the quantity of a line entered in packs. The size on the
// line stands; without one it is the product's.
func (h purchaseOrderHooks) packLine(ctx context.Context, line map[string]any) (packs.Packs, error) {
	p, err := packs.FromLine(line)
	if err != nil {
		return packs.Packs{}, err
	}
	if !p.Used() {
		for _, field := range []string{packs.FieldQuantity, packs.FieldSize, packs.FieldPrice} {
			delete(line, field)
		}
		return packs.Packs{}, nil
	}
	p, err = itemunits.Resolve(ctx, h.port, itemunits.Item{
		ProductID: strings.TrimSpace(conv.AsString(line["product_id"])),
		VariantID: strings.TrimSpace(conv.AsString(line["product_variant_id"])),
	}, p)
	if err != nil {
		return packs.Packs{}, err
	}
	line[packs.FieldUnit], line[packs.FieldSize], line[packs.FieldQuantity] = p.Unit, p.Size, p.Quantity
	line["quantity"] = p.Units()
	return p, nil
}

// pricePackLine derives a packed line's unit price from the price of a pack.
func pricePackLine(line map[string]any, p packs.Packs) error {
	price := 0.0
	if raw := line[packs.FieldPrice]; raw != nil {
		var ok bool
		if price, ok = conv.AsFloat64(raw); !ok || price < 0 || !validate.NumericFitsScale(price, 10, money.MaxDecimals) {
			return apperr.Validation("the price of one " + p.Unit + " must be zero or more, with at most four decimal places").
				WithDetails(map[string]any{"field": packs.FieldPrice})
		}
	}
	line[packs.FieldPrice] = price
	line["unit_price"] = money.Round(p.UnitPrice(price), money.MaxDecimals)
	return nil
}

// repackLine carries a change of a stored line over to its packs: patch ends
// with every field that follows from the packs, and merged is the whole line.
func (h purchaseOrderHooks) repackLine(ctx context.Context, current, patch, merged map[string]any) error {
	packed := current[packs.FieldQuantity] != nil
	sent, setsPacks := patch[packs.FieldQuantity]
	if setsPacks && (sent == nil || sent == "") {
		// Ordered by the unit from now on.
		if packed && patch[packs.FieldUnit] == nil {
			patch[packs.FieldUnit], merged[packs.FieldUnit] = nil, nil
		}
		packs.Clear(patch)
		packs.Clear(merged)
		return nil
	}
	if !packed && !setsPacks {
		delete(patch, packs.FieldSize)
		delete(patch, packs.FieldPrice)
		return nil
	}
	unit := conv.AsString(current[packs.FieldUnit])
	if packed {
		_, setsPrice := patch[packs.FieldPrice]
		if f, changed := firstChangedField(patch, current, []string{"quantity"}); changed && !setsPacks {
			return apperr.Validation("this line is ordered by the " + unit + "; change the number of packs instead").WithDetails(map[string]any{"field": f})
		}
		if f, changed := firstChangedField(patch, current, []string{"unit_price"}); changed && !setsPrice {
			return apperr.Validation("this line is ordered by the " + unit + "; change the price of a pack instead").WithDetails(map[string]any{"field": f})
		}
	}
	// Another unit or another product has another size.
	if _, setsSize := patch[packs.FieldSize]; !setsSize {
		if _, changed := firstChangedField(patch, current, []string{packs.FieldUnit, "product_id", "product_variant_id"}); changed || !packed {
			merged[packs.FieldSize] = nil
		}
	}
	if !packed && setsPacks && patch[packs.FieldPrice] == nil && conv.ToFloat64(current["unit_price"]) != 0 {
		return apperr.Validation("a line ordered in packs needs the price of a pack").WithDetails(map[string]any{"field": packs.FieldPrice})
	}
	p, err := h.packLine(ctx, merged)
	if err != nil {
		return err
	}
	if quantity, ok := conv.AsFloat64(patch["quantity"]); ok && setsPacks {
		if err := p.CheckUnits(quantity); err != nil {
			return err
		}
	}
	if err := pricePackLine(merged, p); err != nil {
		return err
	}
	for _, field := range []string{packs.FieldUnit, packs.FieldSize, packs.FieldQuantity, packs.FieldPrice, "quantity", "unit_price"} {
		patch[field] = merged[field]
	}
	return nil
}
