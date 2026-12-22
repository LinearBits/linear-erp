package entitypolicy

import (
	"fmt"
	"slices"
	"testing"
)

func TestRowAlternativesMatchTheRowsTheirSQLAsksFor(t *testing.T) {
	var args []any
	alternatives := RowAlternatives{
		{"created_by": "u1"},
		{"warehouse_id": map[string]any{"$in": []any{"north", "south"}}},
		{"owner_id": nil, "status": "open"},
	}
	sql, err := alternatives.SQL(
		func(column string) (string, error) { return column, nil },
		func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) },
	)
	if err != nil {
		t.Fatal(err)
	}
	want := "((created_by = $1) OR (warehouse_id IN ($2, $3)) OR (COALESCE(owner_id::text, '') = '' AND status = $4))"
	if sql != want || !slices.Equal(args, []any{"u1", "north", "south", "open"}) {
		t.Fatalf("sql = %s args = %v", sql, args)
	}
	for name, tc := range map[string]struct {
		row  map[string]any
		want bool
	}{
		"own row":               {map[string]any{"created_by": "u1"}, true},
		"a branch of theirs":    {map[string]any{"created_by": "u2", "warehouse_id": "south"}, true},
		"another branch":        {map[string]any{"created_by": "u2", "warehouse_id": "west", "owner_id": "x"}, false},
		"only half of the last": {map[string]any{"created_by": "u2", "status": "open", "owner_id": "u3"}, false},
		"unassigned and open":   {map[string]any{"status": "open"}, true},
	} {
		if got := alternatives.Matches(tc.row); got != tc.want {
			t.Errorf("%s: matches = %t, want %t", name, got, tc.want)
		}
	}
}

// A scope that lost its conditions shows nothing, never everything.
func TestRowAlternativesWithoutConditionsMatchNothing(t *testing.T) {
	for name, alternatives := range map[string]RowAlternatives{
		"none":            {},
		"an empty one":    {{}},
		"an empty branch": {{"warehouse_id": map[string]any{"$in": []any{}}}},
	} {
		sql, err := alternatives.SQL(func(c string) (string, error) { return c, nil }, func(any) string { return "?" })
		if err != nil {
			t.Fatal(err)
		}
		if sql != "FALSE" && sql != "(FALSE)" && sql != "((FALSE))" {
			t.Errorf("%s: sql = %s", name, sql)
		}
		if alternatives.Matches(map[string]any{"id": "1", "warehouse_id": ""}) {
			t.Errorf("%s matched a row", name)
		}
	}
	if _, err := (RowAlternatives{{"id": 3}}).SQL(func(c string) (string, error) { return c, nil }, func(any) string { return "?" }); err == nil {
		t.Error("a value the filter cannot write was accepted")
	}
}
