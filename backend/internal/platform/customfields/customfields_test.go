package customfields

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func sample() Fields {
	return Fields{
		{Key: "area", Label: "Delivery area", Type: Choice, Options: []string{"North", "South"}, Required: true},
		{Key: "floor", Label: "Floor", Type: Number},
		{Key: "since", Label: "Customer since", Type: Date},
		{Key: "vip", Label: "VIP", Type: YesNo},
		{Key: "note", Label: "Gate code", Type: Text},
		{Key: "old", Label: "Old", Type: Text, Retired: true},
	}
}

func TestForUpdateStoresEachTypeInOneForm(t *testing.T) {
	got, err := sample().ForUpdate(map[string]any{"area": " north ", "floor": "12.50", "since": "2026-02-01", "vip": "Yes", "note": "  "})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"area": "North", "floor": 12.5, "since": "2026-02-01", "vip": true, "note": nil}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestForUpdateRefusesWhatAFieldDoesNotTake(t *testing.T) {
	for name, values := range map[string]map[string]any{
		"unknown field":        {"nope": "x"},
		"retired field":        {"old": "x"},
		"other choice":         {"area": "West"},
		"required and emptied": {"area": nil},
		"text for a number":    {"floor": "ground"},
		"not a number":         {"floor": "NaN"},
		"number too long":      {"floor": 1e16},
		"no such day":          {"since": "2026-02-30"},
		"date with a time":     {"since": "2026-02-01T10:00:00Z"},
		"maybe":                {"vip": "maybe"},
		"list for text":        {"note": []any{"a"}},
		"object for a number":  {"floor": map[string]any{"$gt": 1}},
		"text too long":        {"note": strings.Repeat("x", maxText+1)},
	} {
		if got, err := sample().ForUpdate(values); err == nil {
			t.Errorf("%s: stored %v", name, got)
		}
	}
}

func TestForCreateAsksForRequiredFields(t *testing.T) {
	if _, err := sample().ForCreate(map[string]any{"floor": 1.0}); err == nil || !strings.Contains(err.Error(), "Delivery area is required") {
		t.Fatalf("err = %v", err)
	}
	got, err := sample().ForCreate(map[string]any{"area": "South", "note": nil})
	if err != nil || !reflect.DeepEqual(got, map[string]any{"area": "South"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestRestoreLeavesRetiredFieldsAndRemovedChoices(t *testing.T) {
	got := sample().Restore(Snapshot{"area": "East", "floor": 3.0, "old": "kept", "gone": 1})
	want := map[string]any{"floor": 3.0, "since": nil, "vip": nil, "note": nil}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestFilterBindsTheKeyAndEveryValue(t *testing.T) {
	for name, tc := range map[string]struct {
		field string
		raw   any
		sql   string
		args  []any
	}{
		"choice":       {"area", "North", `(custom_fields @> $1::jsonb) AND custom_fields <> '{}'::jsonb`, []any{`{"area":"North"}`}},
		"no value":     {"note", nil, `custom_fields ->> $1::text IS NULL`, []any{"note"}},
		"part of text": {"note", map[string]any{"$contains": "%'; --"}, `strpos(lower(custom_fields ->> $1::text), lower($2::text)) > 0`, []any{"note", "%'; --"}},
		"range":        {"floor", map[string]any{"$gte": "2", "$lt": 5.0}, `custom_fields -> $1::text >= $2::jsonb AND custom_fields -> $3::text < $4::jsonb`, []any{"floor", "2", "floor", "5"}},
		"not a choice": {"area", map[string]any{"$ne": "North"}, `NOT (custom_fields @> $1::jsonb)`, []any{`{"area":"North"}`}},
		"two dates":    {"since", map[string]any{"$in": []any{"2026-01-01", "2026-01-02"}}, `(custom_fields @> $1::jsonb OR custom_fields @> $2::jsonb) AND custom_fields <> '{}'::jsonb`, []any{`{"since":"2026-01-01"}`, `{"since":"2026-01-02"}`}},
	} {
		filter, err := sample().Filter(Prefix+tc.field, tc.raw)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var args []any
		sql, err := filter.SQL(func(v any) string {
			args = append(args, v)
			return fmt.Sprintf("$%d", len(args))
		})
		if err != nil || sql != "("+tc.sql+")" || !reflect.DeepEqual(args, tc.args) {
			t.Errorf("%s: %s %v, %v", name, sql, args, err)
		}
	}
}

func TestFilterRefusesWhatIsNotThere(t *testing.T) {
	for name, tc := range map[string]struct {
		field string
		raw   any
	}{
		"unknown":            {Prefix + "nope", "x"},
		"retired":            {Prefix + "old", "x"},
		"not a key":          {Prefix + "a') OR 1=1 --", "x"},
		"range on text":      {Prefix + "note", map[string]any{"$gt": "a"}},
		"contains on number": {Prefix + "floor", map[string]any{"$contains": "1"}},
		"unknown operator":   {Prefix + "note", map[string]any{"$regex": "a"}},
		"empty list":         {Prefix + "area", map[string]any{"$in": []any{}}},
		"no condition":       {Prefix + "area", map[string]any{}},
		"wrong value":        {Prefix + "floor", "abc"},
	} {
		if got, err := sample().Filter(tc.field, tc.raw); err == nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestCheckDefinition(t *testing.T) {
	got, err := Field{Entity: "sales_order", Label: "  Driver\n name ", Type: Text, Options: []string{"ignored"}}.Check()
	if err != nil || got.Entity != "SalesOrder" || got.Label != "Driver name" || len(got.Options) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
	for name, f := range map[string]Field{
		"other record":   {Entity: "Sale", Label: "x", Type: Text},
		"no name":        {Entity: "Customer", Label: " ", Type: Text},
		"no type":        {Entity: "Customer", Label: "x"},
		"no choices":     {Entity: "Customer", Label: "x", Type: Choice, Options: []string{" "}},
		"choice twice":   {Entity: "Customer", Label: "x", Type: Choice, Options: []string{"A", "a"}},
		"unknown type":   {Entity: "Customer", Label: "x", Type: "json"},
		"name too long":  {Entity: "Customer", Label: strings.Repeat("x", 81), Type: Text},
		"hint too long":  {Entity: "Customer", Label: "x", Type: Text, Help: strings.Repeat("x", 201)},
		"choice too big": {Entity: "Customer", Label: "x", Type: Choice, Options: []string{strings.Repeat("x", 101)}},
	} {
		if _, err := f.Check(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestNewKey(t *testing.T) {
	taken := map[string]bool{"area": true, "area_1": true}
	for label, want := range map[string]string{
		"Delivery area":           "delivery_area",
		"Area":                    "area_2",
		"  VAT no. (old) ":        "vat_no_old",
		"منطقة التوصيل":           "field_1",
		"2nd phone":               "field_2nd_phone",
		strings.Repeat("ab ", 30): "ab_ab_ab_ab_ab_ab_ab_ab_ab_ab_ab_a",
	} {
		got := NewKey(label, func(key string) bool { return taken[key] })
		if got != want || !keyPattern.MatchString(got) {
			t.Errorf("%q: %q, want %q", label, got, want)
		}
	}
}

// A company's rule on a new record is asked before the values are checked. It
// has to see them as the record will keep them, and what no field takes as it
// was sent.
func TestStoredIsWhatARecordWillKeep(t *testing.T) {
	got := sample().Stored(map[string]any{"floor": "5", "area": " North ", "vip": "true", "unknown": "x"})
	want := map[string]any{"floor": 5.0, "area": "North", "vip": true, "unknown": "x"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if got := sample().Stored(map[string]any{"floor": "many", "area": "East"}); !reflect.DeepEqual(got, map[string]any{"floor": "many", "area": "East"}) {
		t.Errorf("what no field takes became %v", got)
	}
}
