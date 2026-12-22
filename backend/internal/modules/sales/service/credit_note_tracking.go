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
// shipped are still with the customer, after the notes that took some back.
func setShippedPicks(lines []creditLine, notes []map[string]any) {
	back := map[string]float64{}
	key := func(item map[string]any, kind, number string) string {
		return creditLineKey(item) + "|" + kind + "|" + number
	}
	for _, note := range notes {
		for _, entry := range conv.ExtractItems(note["items"]) {
			item, _ := entry.(map[string]any)
			if item == nil || !conv.ToBool(item["restock"]) {
				continue
			}
			picks := linePicksOf(item)
			for _, sn := range picks.serials {
				back[key(item, "serial", sn)]++
			}
			for _, b := range picks.batches {
				back[key(item, "batch", b.BatchNumber)] += b.Quantity
			}
		}
	}
	for i := range lines {
		item := lines[i].item
		picks := linePicksOf(item)
		for _, sn := range picks.serials {
			if back[key(item, "serial", sn)] == 0 {
				lines[i].shipped.serials = append(lines[i].shipped.serials, sn)
			}
		}
		for _, b := range picks.batches {
			k := key(item, "batch", b.BatchNumber)
			took := math.Min(back[k], b.Quantity)
			back[k] -= took
			if b.Quantity -= took; b.Quantity > serialBatchEpsilon {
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
