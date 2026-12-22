package itemunits

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// UnpackLines derives the quantity of the document lines entered in packs. A
// line that carries the size of its pack keeps it, so a document saved again
// after the product's pack changed still says what was agreed.
func UnpackLines(ctx context.Context, port plugincaps.CRUDPort, lines []any) error {
	pending := map[int]packs.Packs{}
	var items []Item
	for i, raw := range lines {
		line, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		p, err := packs.FromLine(line)
		if err != nil {
			return err
		}
		if !p.Used() {
			for _, field := range []string{packs.FieldSize, packs.FieldQuantity, packs.FieldPrice} {
				delete(line, field)
			}
			continue
		}
		if p.Size == 0 {
			pending[i] = p
			items = append(items, lineItem(line))
			continue
		}
		if err := unpack(line, p); err != nil {
			return err
		}
	}
	if len(pending) == 0 {
		return nil
	}
	loaded, err := Load(ctx, port, items)
	if err != nil {
		return err
	}
	for i, p := range pending {
		line := lines[i].(map[string]any)
		if p, err = complete(loaded, lineItem(line), p); err != nil {
			return err
		}
		if err := unpack(line, p); err != nil {
			return err
		}
	}
	return nil
}

// PriceLines settles the price of each line in packs: the price of a pack
// when it has one, else that many units at the line's unit price. The unit
// price is then a pack's price over its size, unrounded; the line's money is
// packs times the price of one (docpricing).
func PriceLines(lines []any) error {
	for _, raw := range lines {
		line, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		p, err := packs.FromLine(line)
		if err != nil {
			return err
		}
		if !p.Used() || p.Size == 0 {
			continue
		}
		price, valid := 0.0, true
		if sent := line[packs.FieldPrice]; sent != nil {
			price, valid = conv.AsFloat64(sent)
		} else if unit := line["unit_price"]; unit != nil {
			price, valid = conv.AsFloat64(unit)
			price = money.Round(price*p.Size, money.MaxDecimals)
		}
		if !valid || price < 0 {
			return apperr.Validation("the price of one " + p.Unit + " must be zero or more").WithDetails(map[string]any{"field": packs.FieldPrice})
		}
		line[packs.FieldPrice], line["unit_price"] = price, p.UnitPrice(price)
	}
	return nil
}

func lineItem(line map[string]any) Item {
	return Item{
		ProductID: strings.TrimSpace(conv.AsString(line["product_id"])),
		VariantID: strings.TrimSpace(conv.AsString(conv.FirstNonNil(line["product_variant_id"], line["variant_id"]))),
	}
}

func unpack(line map[string]any, p packs.Packs) error {
	if err := p.Check(); err != nil {
		return err
	}
	if sent, ok := conv.AsFloat64(line["quantity"]); ok && validate.NumericFitsScale(sent, 10, money.MaxDecimals) {
		if err := p.CheckUnits(sent); err != nil {
			return err
		}
	}
	line[packs.FieldUnit], line[packs.FieldSize], line[packs.FieldQuantity] = p.Unit, p.Size, p.Quantity
	line["quantity"] = p.Units()
	return nil
}
