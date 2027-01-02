package receiving

import (
	"context"
	"fmt"
	"math"
	"strings"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/itemunits"
)

// unpackLine settles the packs of received line i: the quantity in the
// product's own unit follows from them.
func (r *receiver) unpackLine(ctx context.Context, i int, item itemunits.Item, in *receivingtypes.InPacks, quantity *float64) error {
	if in.PackQuantity == 0 {
		*in = receivingtypes.InPacks{}
		return nil
	}
	p, err := itemunits.Resolve(ctx, r.crud, item, packs.Packs{Unit: strings.TrimSpace(in.UnitOfMeasure), Size: in.UnitsPerPack, Quantity: in.PackQuantity})
	if err == nil {
		err = p.CheckUnits(*quantity)
	}
	if err != nil {
		return fmt.Errorf("line %d: %w", i+1, err)
	}
	*in = receivingtypes.InPacks{UnitOfMeasure: p.Unit, UnitsPerPack: p.Size, PackQuantity: p.Quantity}
	*quantity = p.Units()
	return nil
}

// unpackOrderLines settles the received lines in packs. The pack an order
// line was ordered in keeps the size it had then.
func (r *receiver) unpackOrderLines(ctx context.Context, requested []receivingtypes.ReceivePurchaseOrderLine, poLines []orderLine) error {
	for i := range requested {
		req := &requested[i]
		lineID := strings.TrimSpace(req.PurchaseOrderLineID)
		item := itemunits.Item{ProductID: strings.TrimSpace(req.ProductID), VariantID: strings.TrimSpace(req.VariantID)}
		var matched *orderLine
		for j := range poLines {
			line := &poLines[j]
			if lineID != "" {
				if line.ID != lineID {
					continue
				}
				matched = line
				break
			}
			if item.ProductID != line.ProductID || (item.VariantID != "" && item.VariantID != line.VariantID) {
				continue
			}
			if matched == nil {
				matched = line
			}
			if line.Ordered > line.Received {
				matched = line
				break
			}
		}
		if matched != nil {
			if item.ProductID == "" {
				item = itemunits.Item{ProductID: matched.ProductID, VariantID: matched.VariantID}
			}
			if req.PackQuantity > 0 && req.UnitsPerPack == 0 && matched.Unit != "" && strings.EqualFold(strings.TrimSpace(req.UnitOfMeasure), matched.Unit) {
				req.UnitsPerPack = matched.UnitsPerPack
			}
		}
		if err := r.unpackLine(ctx, i, item, &req.InPacks, &req.Quantity); err != nil {
			return err
		}
	}
	return nil
}

// orderedPacks is quantity of an order line in the packs it was ordered in,
// when it is a whole number of them and the receipt did not say.
func orderedPacks(sent receivingtypes.InPacks, line orderLine, quantity float64) receivingtypes.InPacks {
	if sent.PackQuantity > 0 || line.Unit == "" || line.UnitsPerPack <= 0 {
		return sent
	}
	count := money.Round(quantity/line.UnitsPerPack, money.MaxDecimals)
	p := packs.Packs{Unit: line.Unit, Size: line.UnitsPerPack, Quantity: count}
	if count < 1 || count != math.Trunc(count) || p.Units() != quantity {
		return receivingtypes.InPacks{}
	}
	return receivingtypes.InPacks{UnitOfMeasure: p.Unit, UnitsPerPack: p.Size, PackQuantity: p.Quantity}
}

// costPack derives the unit cost of a quick receipt line from the cost of a
// pack, unrounded: the line's money is packs times that cost.
func costPack(l *receivingtypes.QuickReceiveLine) error {
	if !(l.PackCost >= 0) || !validate.NumericFitsScale(l.PackCost, 10, money.MaxDecimals) {
		return apperr.Validation("the cost of one " + l.UnitOfMeasure + " must be zero or more, with at most four decimal places")
	}
	l.UnitCost = l.PackCost / l.UnitsPerPack
	return nil
}

// amount is the line's value at cost, unrounded.
func (l receiptLine) amount() float64 {
	if l.PackCost != nil && l.PackQuantity > 0 {
		return packs.Amount(l.PackQuantity, *l.PackCost)
	}
	return l.Quantity * l.UnitCost
}

// samePacks reports whether a retried line names the packs it was posted in.
func samePacks(line, posted receiptLine) bool {
	return strings.EqualFold(line.UnitOfMeasure, posted.UnitOfMeasure) && line.UnitsPerPack == posted.UnitsPerPack &&
		line.PackQuantity == posted.PackQuantity && line.PackCost != nil && posted.PackCost != nil && *line.PackCost == *posted.PackCost
}
