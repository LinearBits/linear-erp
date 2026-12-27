package erp

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

func TestEvaluateConditionComparesTypedValues(t *testing.T) {
	cases := []struct {
		name     string
		actual   any
		operator string
		expected any
		want     bool
	}{
		{"a million equals its text", 1000000.0, "equals", "1000000", true},
		{"a million equals a padded decimal", 1000000.0, "equals", "1000000.00", true},
		{"decimal fraction equals its text", 0.1, "equals", "0.1", true},
		{"different numbers are not equal", 1000000.0, "equals", "1000001", false},
		{"large amount not_equals itself is false", 2500000.0, "not_equals", 2500000, false},
		{"number never equals non-numeric text", 5.0, "equals", "five", false},
		{"missing field equals the empty string", nil, "equals", "", true},
		{"missing field is not the word nil", nil, "equals", "<nil>", false},
		{"missing field not_equals empty is false", nil, "not_equals", "", false},
		{"missing field does not contain nil", nil, "contains", "nil", false},
		{"missing field not_contains anything", nil, "not_contains", "nil", true},
		{"text contains text", "overdue invoice", "contains", "due", true},
		{"text does not contain nothing", "overdue invoice", "contains", "", false},
		{"a postcode is not a number", "0123", "equals", "123", false},
		{"a postcode equals itself", "0123", "equals", "0123", true},
		{"a number does not equal a postcode", 123.0, "not_equals", "0123", true},
		{"half equals half", "0.5", "equals", ".50", true},
		{"list contains a typed member", []any{1.0, 2.0, 3.0}, "contains", "2", true},
		{"list does not contain a stranger", []any{"a", "b"}, "contains", "c", false},
		{"boolean equals its word", true, "equals", "true", true},
		{"boolean does not equal a number", true, "equals", 1.0, false},
		{"dates compare as instants", "2026-03-01", "equals", "2026-03-01T00:00:00Z", true},
		{"later date is greater", "2026-03-02T08:00:00Z", "gt", "2026-03-01", true},
		{"numeric text orders numerically", "10", "gt", "9", true},
		{"plain text orders alphabetically", "pear", "gt", "apple", true},
		{"amount at the threshold is gte", 1000.0, "gte", "1000.00", true},
		{"amount below the threshold is lt", 999.99, "lt", 1000, true},
		{"missing field is not greater", nil, "gt", 0, false},
		{"missing field is not less", nil, "lte", 10, false},
		{"missing field is empty", nil, "is_empty", nil, true},
		{"blank text is empty", "  ", "is_empty", nil, true},
		{"empty list is empty", []any{}, "is_empty", nil, true},
		{"zero is not empty", 0.0, "is_empty", nil, false},
		{"text is not empty", "x", "is_not_empty", nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := evaluateCondition(tc.actual, tc.operator, tc.expected)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("%#v %s %#v = %v, want %v", tc.actual, tc.operator, tc.expected, got, tc.want)
			}
		})
	}
}

func TestEvaluateConditionRefusesMeaninglessOrdering(t *testing.T) {
	if _, err := evaluateCondition(5.0, "gt", "five"); err == nil || !strings.Contains(err.Error(), "cannot order") {
		t.Fatalf("ordering a number against text must fail, got %v", err)
	}
	if _, err := evaluateCondition(map[string]any{"a": 1.0}, "lt", 3.0); err == nil {
		t.Fatal("ordering an object must fail")
	}
	if _, err := evaluateCondition(1.0, "between", 2.0); err == nil || !strings.Contains(err.Error(), "unknown condition operator") {
		t.Fatalf("unknown operator must fail, got %v", err)
	}
}

func TestConditionNodeReadsNestedFields(t *testing.T) {
	record := map[string]any{
		"customer":   map[string]any{"tier": "gold", "balance": 1250000.0},
		"items":      []any{map[string]any{"sku": "A-1"}, map[string]any{"sku": "B-2"}},
		"meta.label": "flat key",
	}
	cases := []struct {
		field    string
		operator string
		value    any
		want     bool
	}{
		{"customer.tier", "equals", "gold", true},
		{"customer.balance", "equals", "1250000", true},
		{"items.1.sku", "equals", "B-2", true},
		{"items.5.sku", "is_empty", nil, true},
		{"meta.label", "equals", "flat key", true},
		{"customer.missing.deeper", "is_empty", nil, true},
	}
	for _, tc := range cases {
		res, err := ConditionNode{}.Execute(nodes.NodeContext{
			Ctx:    context.Background(),
			Env:    nodes.Env{},
			Inputs: map[string]any{"field": tc.field, "operator": tc.operator, "value": tc.value, "input": record},
		})
		if err != nil || res.Error != "" {
			t.Fatalf("%s: unexpected failure: %v %s", tc.field, err, res.Error)
		}
		if res.Outputs["result"] != tc.want {
			t.Fatalf("%s %s %v = %v, want %v", tc.field, tc.operator, tc.value, res.Outputs["result"], tc.want)
		}
	}
}

func TestConditionNodeFieldModeDefaultsToEventPayload(t *testing.T) {
	env := nodes.Env{ERPTrigger: &nodes.ERPTriggerData{Payload: map[string]any{"total": 5000000.0}}}
	res, err := ConditionNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(),
		Env: env,
		// The studio sends an empty object for an unwired input.
		Inputs: map[string]any{"field": "total", "operator": "equals", "value": "5000000", "input": map[string]any{}},
	})
	if err != nil || res.Error != "" {
		t.Fatalf("unexpected failure: %v %s", err, res.Error)
	}
	if res.Outputs["result"] != true {
		t.Fatalf("expected the payload total to match, got %#v", res.Outputs)
	}
	if _, both := res.Outputs["false"]; both {
		t.Fatal("only the taken branch key may be emitted")
	}
}

// An input that is set but is not an object must not be swapped for the event
// payload: the condition would be decided on another record.
func TestConditionRefusesAnInputThatIsNotAnObject(t *testing.T) {
	env := nodes.Env{ERPTrigger: &nodes.ERPTriggerData{Payload: map[string]any{"status": "paid"}}}
	res, err := ConditionNode{}.Execute(nodes.NodeContext{
		Ctx: context.Background(), Env: env,
		Inputs: map[string]any{"field": "status", "operator": "equals", "value": "paid", "input": `{"status": "draft", "note": "5" pipe"}`},
	})
	if err != nil || !strings.Contains(res.Error, "input must be a JSON object") {
		t.Fatalf("error = %q (err %v), outputs %#v; want the input refused", res.Error, err, res.Outputs)
	}
}
