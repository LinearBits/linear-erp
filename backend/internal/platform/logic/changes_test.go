package logic

import (
	"reflect"
	"strings"
	"testing"
)

func TestChangesNamesWhatAStepSaysOtherwise(t *testing.T) {
	before := map[string]any{
		"price": 12, "quantity": 2, "product": map[string]any{"name": "Beans", "price": 12.0},
		"note": "same", "$nodes": map[string]any{}, "gone": true,
	}
	after := map[string]any{
		"price": 10.5, "quantity": 2.0, "product": map[string]any{"name": "Beans", "price": 10.5},
		"note": "same", "$nodes": map[string]any{"Table": 1}, "free": false, "nothing": nil,
	}
	got := Changes(before, after)
	want := []FieldChange{
		{Field: "free", After: false},
		{Field: "price", Before: 12, After: 10.5},
		{Field: "product.price", Before: 12.0, After: 10.5},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("changes = %+v, want %+v", got, want)
	}
}

func TestChangesStaySmall(t *testing.T) {
	long, lines := strings.Repeat("é", 500), make([]any, 90)
	many := map[string]any{}
	for i := range lines {
		lines[i] = map[string]any{"sku": "BEANS-1KG", "quantity": i}
		many[strings.Repeat("f", i+1)] = i
	}
	got := Changes(nil, map[string]any{"text": long, "lines": lines, "tags": []any{"a", "b"}})
	want := []FieldChange{
		{Field: "lines", After: "90 entries"},
		{Field: "tags", After: []any{"a", "b"}},
		{Field: "text", After: strings.Repeat("é", maxShown) + "…"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("changes = %+v, want %+v", got, want)
	}
	if got := Changes(nil, many); len(got) != maxChanges {
		t.Fatalf("%d changes are listed, want %d at most", len(got), maxChanges)
	}
	if got := Changes(nil, map[string]any{"a": many, "b": many}); len(got) != maxChanges {
		t.Fatalf("%d changes inside records are listed, want %d at most", len(got), maxChanges)
	}
}

func TestAStepOfADecisionSaysWhatItChanged(t *testing.T) {
	facts := map[string]any{"amount": 150, "region": "EU"}
	draft, err := NewZen().Explain([]byte(explainTreeJDM), facts)
	if err != nil {
		t.Fatal(err)
	}
	live, err := NewZen().ExplainPath([]byte(explainTreeJDM), facts)
	if err != nil {
		t.Fatal(err)
	}
	want := []FieldChange{{Field: "discount", After: 10.0}}
	table, _ := stepByID(draft.Trace, "tbl")
	if !reflect.DeepEqual(table.Changed, want) {
		t.Fatalf("the table changed %+v, want %+v", table.Changed, want)
	}
	table, _ = stepByID(live.Trace, "tbl")
	if !reflect.DeepEqual(table.Changes(), want) || table.Changed != nil || table.Input != nil {
		t.Fatalf("a production run says %+v, want the change on request and no data of its own", table)
	}
	for _, id := range []string{"in", "sw", "out"} {
		if step, _ := stepByID(draft.Trace, id); len(step.Changed) != 0 {
			t.Fatalf("%s changes nothing, got %+v", id, step.Changed)
		}
	}
}
