package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func returnedLine(line int, parts ...any) map[string]any {
	return map[string]any{"id": "item", "product_id": "lamp", "product_name": "Lamp", "source_line": line, "quantity": 3.0, "received": parts}
}

func TestPlanSettlement(t *testing.T) {
	doc := &plugincaps.ReturnDocument{Number: "INV-1", Lines: []plugincaps.ReturnSourceLine{{Line: 0, ProductID: "desk"}, {Line: 1, ProductID: "lamp", VariantID: "red"}}}
	items := []map[string]any{
		returnedLine(1,
			map[string]any{"quantity": 1, "condition": "new", "disposition": "restock"},
			map[string]any{"quantity": 1, "condition": "opened", "disposition": "refurbish"},
			map[string]any{"quantity": 1, "condition": "damaged", "disposition": "scrap"}),
		returnedLine(1, map[string]any{"quantity": 2, "condition": "defective", "disposition": "return_to_vendor", "serial_numbers": []any{"A", "B"}}),
	}
	plan, err := planSettlement(items, doc, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.lines) != 4 || len(plan.leaving) != 2 {
		t.Fatalf("plan = %+v", plan)
	}
	for _, l := range plan.lines {
		if !l.IntoStock || l.Line != 1 {
			t.Fatalf("with stock kept, every part goes in: %+v", l)
		}
	}
	if scrap, back := plan.leaving[0], plan.leaving[1]; scrap.To != plugincaps.ReturnedGoodsScrapped || scrap.VariantID != "red" ||
		back.To != plugincaps.ReturnedGoodsToSupplier || back.Quantity != 2 || len(back.SerialNumbers) != 2 {
		t.Fatalf("leaving = %+v", plan.leaving)
	}
	if plan.leavingFrom[0] != [2]int{0, 2} || plan.leavingFrom[1] != [2]int{1, 0} {
		t.Fatalf("leaving from = %v", plan.leavingFrom)
	}

	plan, err = planSettlement(items, doc, false)
	if err != nil {
		t.Fatal(err)
	}
	if into := []bool{plan.lines[0].IntoStock, plan.lines[1].IntoStock, plan.lines[2].IntoStock, plan.lines[3].IntoStock}; into[0] != true || into[1] != true || into[2] || into[3] {
		t.Fatalf("without stock kept, only what can be sold is back: %v", into)
	}

	for name, c := range map[string]struct {
		items []map[string]any
		want  string
	}{
		"nothing came":     {[]map[string]any{returnedLine(1)}, "nothing arrived"},
		"another product":  {[]map[string]any{returnedLine(0, map[string]any{"quantity": 1, "condition": "new", "disposition": "restock"})}, "not matched"},
		"no line":          {[]map[string]any{{"product_id": "lamp", "source_line": nil, "received": []any{map[string]any{"quantity": 1}}}}, "not matched"},
		"a line that left": {[]map[string]any{returnedLine(7, map[string]any{"quantity": 1})}, "not matched"},
	} {
		if _, err := planSettlement(c.items, doc, true); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func TestCheckReceivedParts(t *testing.T) {
	item := returnedLine(1)
	good := receivedPartInput{Quantity: 2, Condition: " Damaged ", Disposition: "SCRAP"}
	parts, err := checkReceivedParts(item, []receivedPartInput{good, {Quantity: 0}, {Quantity: 1, Condition: "new", Disposition: "restock"}})
	if err != nil || len(parts) != 2 || parts[0].Condition != "damaged" || parts[0].Disposition != "scrap" || partsTotal(parts) != 3 {
		t.Fatalf("parts = %+v, %v", parts, err)
	}
	if parts, err = checkReceivedParts(item, nil); err != nil || parts != nil {
		t.Fatalf("nothing = %+v, %v", parts, err)
	}
	for name, c := range map[string]struct {
		part receivedPartInput
		want string
	}{
		"more than approved": {receivedPartInput{Quantity: 4, Condition: "new", Disposition: "restock"}, "3 of Lamp was approved"},
		"less than nothing":  {receivedPartInput{Quantity: -1, Condition: "new", Disposition: "restock"}, "at most four decimals"},
		"no condition":       {receivedPartInput{Quantity: 1, Disposition: "restock"}, "condition"},
		"nowhere to go":      {receivedPartInput{Quantity: 1, Condition: "new"}, "where"},
		"a serial twice":     {receivedPartInput{Quantity: 2, Condition: "new", Disposition: "restock", SerialNumbers: []string{"A", "A"}}, "twice"},
		"a serial too few":   {receivedPartInput{Quantity: 2, Condition: "new", Disposition: "restock", SerialNumbers: []string{"A"}}, "2 serial number"},
		"batches that miss":  {receivedPartInput{Quantity: 2, Condition: "new", Disposition: "restock", Batches: []plugincaps.StockBatch{{BatchNumber: "B", Quantity: 1}}}, "add up"},
	} {
		if _, err := checkReceivedParts(item, []receivedPartInput{c.part}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func TestMatchSourceLine(t *testing.T) {
	doc := &plugincaps.ReturnDocument{Number: "INV-1", Lines: []plugincaps.ReturnSourceLine{
		{ProductID: "lamp", VariantID: "red", Returnable: 1}, {ProductID: "lamp", VariantID: "blue", Returnable: 5}, {Name: "Delivery", Returnable: 1},
	}}
	if at, err := matchSourceLine(map[string]any{"product_id": "lamp", "quantity": 3}, doc); err != nil || at != 1 {
		t.Fatalf("any lamp = %d, %v", at, err)
	}
	if at, err := matchSourceLine(map[string]any{"product_id": "lamp", "product_variant_id": "red", "quantity": 1}, doc); err != nil || at != 0 {
		t.Fatalf("the red one = %d, %v", at, err)
	}
	if _, err := matchSourceLine(map[string]any{"product_id": "lamp", "product_variant_id": "red", "product_name": "Lamp", "quantity": 2}, doc); err == nil || !strings.Contains(err.Error(), "only 1 of Lamp") {
		t.Fatalf("too many = %v", err)
	}
	if _, err := matchSourceLine(map[string]any{"product_id": "desk", "product_name": "Desk", "quantity": 1}, doc); err == nil || !strings.Contains(err.Error(), "no Desk") {
		t.Fatalf("not on it = %v", err)
	}
}
