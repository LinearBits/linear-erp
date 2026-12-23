package service

import (
	"fmt"
	"math"
	"slices"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// linePicks are the serials and batches of one invoice or credit note line.
type linePicks struct {
	serials []string
	batches []types.SaleBatchPick
}

func linePicksOf(item map[string]any) linePicks {
	var out linePicks
	for _, line := range recordedLinePicks([]any{item}) {
		out.serials = append(out.serials, line.SerialNumbers...)
		out.batches = append(out.batches, line.Batches...)
	}
	return out
}

func batchPickTotal(picks []types.SaleBatchPick) float64 {
	total := 0.0
	for _, p := range picks {
		total += p.Quantity
	}
	return total
}

// setShippedPicks works out which of the serials and batches each invoice line
// shipped are still with the customer, after the notes that took some back. A
// note that says which line it credited takes them off that line, any other off
// the first lines that shipped them.
func setShippedPicks(lines []creditLine, notes []map[string]any) {
	type unit struct {
		line         int // -1 when the note does not say
		key          string
		kind, number string
	}
	back := map[unit]float64{}
	for _, note := range notes {
		for _, entry := range conv.ExtractItems(note["items"]) {
			item, _ := entry.(map[string]any)
			if item == nil || !conv.ToBool(item["restock"]) {
				continue
			}
			at := unit{line: creditedLineIndex(lines, item), key: creditLineKey(item)}
			picks := linePicksOf(item)
			for _, sn := range picks.serials {
				at.kind, at.number = "serial", sn
				back[at]++
			}
			for _, b := range picks.batches {
				at.kind, at.number = "batch", b.BatchNumber
				back[at] += b.Quantity
			}
		}
	}
	take := func(line int, key, kind, number string, quantity float64) float64 {
		for _, i := range []int{line, -1} {
			at := unit{line: i, key: key, kind: kind, number: number}
			took := math.Min(back[at], quantity)
			back[at] -= took
			quantity -= took
		}
		return quantity
	}
	for i := range lines {
		key, picks := creditLineKey(lines[i].item), linePicksOf(lines[i].item)
		for _, sn := range picks.serials {
			if take(i, key, "serial", sn, 1) > serialBatchEpsilon {
				lines[i].shipped.serials = append(lines[i].shipped.serials, sn)
			}
		}
		for _, b := range picks.batches {
			if b.Quantity = take(i, key, "batch", b.BatchNumber, b.Quantity); b.Quantity > serialBatchEpsilon {
				lines[i].shipped.batches = append(lines[i].shipped.batches, b)
			}
		}
	}
}

// returnedPicks checks the serials and batches a restocked line names against
// what its invoice line shipped. A line that names none takes back all that is
// left when that is the quantity returned. An invoice line that names none
// itself leaves the check to inventory.
func returnedPicks(l creditLine, r CreditNoteLineInput) (linePicks, error) {
	shipped := linePicksOf(l.item)
	out := linePicks{serials: r.SerialNumbers, batches: r.Batches}
	if len(shipped.serials) > 0 {
		if len(out.serials) == 0 && math.Abs(float64(len(l.shipped.serials))-r.Quantity) <= serialBatchEpsilon {
			out.serials = l.shipped.serials
		}
		serials, err := checkLineSerials(l.name, r.Quantity, out.serials)
		if err != nil {
			return out, apperr.Validation(fmt.Sprintf("choose the %s serial number(s) of %s that came back", formatQty(r.Quantity), l.name))
		}
		for _, sn := range serials {
			if !slices.Contains(l.shipped.serials, sn) {
				return out, apperr.Validation(fmt.Sprintf("serial number %s of %s was not sold on this invoice, or already came back", sn, l.name))
			}
		}
		out.serials = serials
	}
	if len(shipped.batches) > 0 {
		if len(out.batches) == 0 && math.Abs(batchPickTotal(l.shipped.batches)-r.Quantity) <= serialBatchEpsilon {
			out.batches = l.shipped.batches
		}
		batches, err := checkLineBatches(l.name, r.Quantity, out.batches)
		if err != nil {
			return out, apperr.Validation(fmt.Sprintf("choose the batches the %s returned unit(s) of %s came from", formatQty(r.Quantity), l.name))
		}
		for _, b := range batches {
			left := 0.0
			for _, sold := range l.shipped.batches {
				if sold.BatchNumber == b.BatchNumber {
					left += sold.Quantity
				}
			}
			if b.Quantity > left+serialBatchEpsilon {
				return out, apperr.Validation(fmt.Sprintf("only %s of batch %s of %s is left to put back in stock", formatQty(left), b.BatchNumber, l.name))
			}
		}
		out.batches = batches
	}
	return out, nil
}
