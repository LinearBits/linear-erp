package erp

import (
	"fmt"
	"math/big"
	"reflect"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

// --- erp-condition ---

type ConditionNode struct{}

var conditionType = nodes.NodeType{
	ID: "erp-condition", Name: "ERP Condition", Type: "erp-condition",
	Category:    nodes.CategoryLogic,
	Description: "Compare a field value and branch the workflow.", Icon: "git-branch",
	Tags: []string{"ERP", "Logic", "Condition"},
	Inputs: []nodes.Parameter{
		{Name: "cel_expression", Type: "string", Description: "CEL expression. Payload fields are bare names; input and entity are the record. When set, field and operator are ignored."},
		{Name: "field", Type: "string", Description: "Field to compare when cel_expression is empty. A dotted path reads nested values (customer.tier, items.0.sku)."},
		{Name: "operator", Type: "string", Description: "One of: " + conditionOperators},
		{Name: "value", Type: "any", Description: "Expected value. Numbers compare as numbers and dates as dates."},
		{Name: "input", Type: "json", Description: "Object to read field from (defaults to event payload)"},
	},
	Outputs: []nodes.Parameter{
		{Name: "true", Type: "boolean", Description: "Branch taken when condition is true"},
		{Name: "false", Type: "boolean", Description: "Branch taken when condition is false"},
		{Name: "result", Type: "boolean", Description: "Condition result"},
	},
}

// conditionOperators lists the operators of the field mode in the order the
// inspector offers them.
const conditionOperators = "equals, not_equals, contains, not_contains, gt, lt, gte, lte, is_empty, is_not_empty"

func (ConditionNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	result, err := conditionResult(nc)
	if err != nil {
		return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
	}
	// Only the taken branch key is emitted: the executor skips the branch whose
	// key is absent.
	outputs := map[string]any{"result": result}
	if result {
		outputs["true"] = true
	} else {
		outputs["false"] = false
	}
	return nodes.NodeResult{Outputs: outputs}, nil
}

func conditionResult(nc nodes.NodeContext) (bool, error) {
	source, err := nodes.ObjectInput(nc.Inputs["input"], "input")
	if err != nil {
		return false, err
	}
	if len(source) == 0 {
		source = nodes.EventPayload(nc.Env)
	}
	if expression := nodes.CoerceString(nc.Inputs["cel_expression"]); expression != "" {
		if source == nil {
			source = map[string]any{}
		}
		raw, err := plogic.EvalRecord(nc.Ctx, expression, source)
		if err != nil {
			return false, err
		}
		return nodes.CoerceBool(raw), nil
	}
	actual := lookupPath(source, nodes.CoerceString(nc.Inputs["field"]))
	return evaluateCondition(actual, nodes.CoerceString(nc.Inputs["operator"]), nc.Inputs["value"])
}

// lookupPath reads field from source. A key that contains dots wins over the
// nested reading, so "customer.tier" finds both {"customer.tier": …} and
// {"customer": {"tier": …}}; a numeric segment indexes a list.
func lookupPath(source map[string]any, field string) any {
	if source == nil || field == "" {
		return nil
	}
	if v, ok := source[field]; ok {
		return v
	}
	var current any = source
	for _, segment := range strings.Split(field, ".") {
		switch node := current.(type) {
		case map[string]any:
			current = node[segment]
		case []any:
			index, ok := nodes.ToInt(segment)
			if !ok || index < 0 || index >= len(node) {
				return nil
			}
			current = node[index]
		default:
			return nil
		}
	}
	return current
}

func evaluateCondition(actual any, operator string, expected any) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(operator)) {
	case "equals", "eq", "==":
		return valuesEqual(actual, expected), nil
	case "not_equals", "neq", "!=":
		return !valuesEqual(actual, expected), nil
	case "contains":
		return valueContains(actual, expected), nil
	case "not_contains":
		return !valueContains(actual, expected), nil
	case "gt", ">":
		return ordered(actual, expected, func(c int) bool { return c > 0 })
	case "lt", "<":
		return ordered(actual, expected, func(c int) bool { return c < 0 })
	case "gte", ">=":
		return ordered(actual, expected, func(c int) bool { return c >= 0 })
	case "lte", "<=":
		return ordered(actual, expected, func(c int) bool { return c <= 0 })
	case "is_empty":
		return isEmptyValue(actual), nil
	case "is_not_empty":
		return !isEmptyValue(actual), nil
	default:
		return false, fmt.Errorf("unknown condition operator %q; supported: %s", operator, conditionOperators)
	}
}

// valuesEqual compares two values by what they mean, not by how they print:
// numbers as exact decimals (1000000 equals "1000000.00"), dates as instants,
// booleans as booleans, and everything else as text with a missing value
// equal to the empty string. Digits behind a leading zero are a code, such as
// a barcode or a postcode: "0123" is not "123".
func valuesEqual(a, b any) bool {
	if isCode(a) || isCode(b) {
		return nodes.CoerceString(a) == nodes.CoerceString(b)
	}
	if c, ok := compareTyped(a, b); ok {
		return c == 0
	}
	if ab, ok := a.(bool); ok {
		return boolEquals(ab, b)
	}
	if bb, ok := b.(bool); ok {
		return boolEquals(bb, a)
	}
	if isComposite(a) || isComposite(b) {
		return reflect.DeepEqual(nodes.NormalizeValue(a), nodes.NormalizeValue(b))
	}
	return nodes.CoerceString(a) == nodes.CoerceString(b)
}

func isCode(v any) bool {
	text, ok := v.(string)
	text = strings.TrimSpace(text)
	return ok && len(text) > 1 && text[0] == '0' && text[1] >= '0' && text[1] <= '9'
}

func boolEquals(want bool, other any) bool {
	if _, isNumber := decimalOf(other); isNumber {
		return false
	}
	got, ok := nodes.ToBool(other)
	return ok && got == want
}

// valueContains reports whether a list holds expected, or whether the text of
// actual contains the text of expected. A missing value contains nothing, and
// nothing contains an empty text.
func valueContains(actual, expected any) bool {
	if list, ok := actual.([]any); ok {
		for _, item := range list {
			if valuesEqual(item, expected) {
				return true
			}
		}
		return false
	}
	part := nodes.CoerceString(expected)
	return actual != nil && part != "" && strings.Contains(nodes.CoerceString(actual), part)
}

// ordered applies an ordering operator. A missing value is neither greater nor
// less than anything; two values that are not both numbers, both dates or both
// text cannot be ordered and fail the node instead of comparing as strings.
func ordered(actual, expected any, accept func(int) bool) (bool, error) {
	if actual == nil || expected == nil {
		return false, nil
	}
	if c, ok := compareTyped(actual, expected); ok {
		return accept(c), nil
	}
	as, aText := actual.(string)
	bs, bText := expected.(string)
	if aText && bText {
		return accept(strings.Compare(as, bs)), nil
	}
	return false, fmt.Errorf("cannot order %s against %s: both must be numbers, dates or text",
		describeValue(actual), describeValue(expected))
}

// compareTyped compares a and b as numbers when both are numbers, or as
// instants when both are dates. ok is false for any other pair.
func compareTyped(a, b any) (c int, ok bool) {
	if da, isA := decimalOf(a); isA {
		if db, isB := decimalOf(b); isB {
			return da.Cmp(db), true
		}
		return 0, false
	}
	if ta, isA := timeOf(a); isA {
		if tb, isB := timeOf(b); isB {
			return ta.Compare(tb), true
		}
	}
	return 0, false
}

// decimalOf reads a number as an exact decimal. A float64 goes through its
// shortest decimal text, so 0.1 from JSON equals the text "0.1".
func decimalOf(v any) (*big.Rat, bool) {
	if _, isBool := v.(bool); isBool {
		return nil, false
	}
	text, isText := v.(string)
	if !isText {
		n, ok := nodes.ToNumber(v)
		if !ok {
			return nil, false
		}
		text = nodes.FormatNumber(n)
	} else if _, ok := nodes.ToNumber(text); !ok {
		return nil, false
	}
	return new(big.Rat).SetString(strings.TrimSpace(text))
}

// dateLayouts are the date shapes ERP records and event payloads carry.
var dateLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", time.DateOnly}

func timeOf(v any) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		return t, true
	case string:
		text := strings.TrimSpace(t)
		for _, layout := range dateLayouts {
			if parsed, err := time.Parse(layout, text); err == nil {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}

func isComposite(v any) bool {
	switch v.(type) {
	case map[string]any, []any:
		return true
	}
	return false
}

func isEmptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

func describeValue(v any) string {
	switch v.(type) {
	case map[string]any:
		return "an object"
	case []any:
		return "a list"
	case bool:
		return "a boolean"
	}
	return fmt.Sprintf("%q", nodes.CoerceString(v))
}
