package service

import (
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
)

func TestReturnedPicks(t *testing.T) {
	batches := func(a, b float64) []types.SaleBatchPick {
		return []types.SaleBatchPick{{BatchNumber: "A", Quantity: a}, {BatchNumber: "B", Quantity: b}}
	}
	lines := []creditLine{
		{name: "Phone", item: map[string]any{"product_id": "phone", "quantity": 3, "serial_numbers": []any{"P1", "P2", "P3"}}},
		{name: "Milk", item: map[string]any{"product_id": "milk", "quantity": 5, "batches": []any{
			map[string]any{"batch_number": "A", "quantity": 4}, map[string]any{"batch_number": "B", "quantity": 1},
		}}},
		{name: "Pen", item: map[string]any{"product_id": "pen", "quantity": 5}},
	}
	setShippedPicks(lines, []map[string]any{{"items": []any{
		map[string]any{"product_id": "phone", "restock": true, "serial_numbers": []any{"P1"}},
		map[string]any{"product_id": "phone", "restock": false, "serial_numbers": []any{"P2"}},
		map[string]any{"product_id": "milk", "restock": true, "batches": []any{map[string]any{"batch_number": "A", "quantity": 1}}},
	}}})
	for _, tc := range []struct {
		name    string
		line    int
		in      CreditNoteLineInput
		serials []string
		batches []types.SaleBatchPick
		refused string
	}{
		{name: "all that is left needs no choice", line: 0, in: CreditNoteLineInput{Quantity: 2}, serials: []string{"P2", "P3"}},
		{name: "a chosen serial", line: 0, in: CreditNoteLineInput{Quantity: 1, SerialNumbers: []string{"P3"}}, serials: []string{"P3"}},
		{name: "part without a choice", line: 0, in: CreditNoteLineInput{Quantity: 1}, refused: "choose the 1 serial number(s)"},
		{name: "a serial that already came back", line: 0, in: CreditNoteLineInput{Quantity: 1, SerialNumbers: []string{"P1"}}, refused: "already came back"},
		{name: "all the batches left", line: 1, in: CreditNoteLineInput{Quantity: 4}, batches: batches(3, 1)},
		{name: "batches short of the quantity", line: 1, in: CreditNoteLineInput{Quantity: 3, Batches: batches(1, 1)}, refused: "choose the batches"},
		{name: "more of a batch than is left", line: 1, in: CreditNoteLineInput{Quantity: 2, Batches: []types.SaleBatchPick{{BatchNumber: "B", Quantity: 2}}}, refused: "only 1 of batch B"},
		{name: "a line that ships neither", line: 2, in: CreditNoteLineInput{Quantity: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := returnedPicks(lines[tc.line], tc.in)
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refused) {
					t.Fatalf("err = %v, want %q", err, tc.refused)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, linePicks{serials: tc.serials, batches: tc.batches}) {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
}

// Two lines of one product may ship the same batch: a note that credited the
// second leaves the first line's units with the customer.
func TestShippedPicksOfTwoLinesWithOneBatch(t *testing.T) {
	line := func() map[string]any {
		return map[string]any{"product_id": "milk", "quantity": 2, "unit_price": 1, "batches": []any{map[string]any{"batch_number": "A", "quantity": 2}}}
	}
	credited := line()
	credited["restock"], credited["credited_invoice_line"] = true, 1
	lines := creditLinesOf([]any{line(), line()}, []map[string]any{{"items": []any{credited}}}, 2)
	if len(lines[1].shipped.batches) != 0 {
		t.Fatalf("the credited line still ships %+v", lines[1].shipped)
	}
	got, err := returnedPicks(lines[0], CreditNoteLineInput{Quantity: 2})
	if want := []types.SaleBatchPick{{BatchNumber: "A", Quantity: 2}}; err != nil || !reflect.DeepEqual(got.batches, want) {
		t.Fatalf("the other line brings back %+v, %v; want %+v", got, err, want)
	}
}
