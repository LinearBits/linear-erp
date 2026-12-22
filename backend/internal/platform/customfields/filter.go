package customfields

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// maxFilterValues is how many values one filter may list.
const maxFilterValues = 500

// Filter is a list filter on one custom value, checked against its
// definition. It is what a query carries under the field's name once
// Fields.Filter has read what the client sent.
type Filter struct {
	Key   string `json:"key"`
	Tests []Test `json:"tests"`
}

// Test is one condition of a Filter.
type Test struct {
	Op     string `json:"op"`
	Type   Type   `json:"type"`
	Values []any  `json:"values"`
}

const (
	opIs       = "$eq"
	opIsNot    = "$ne"
	opOneOf    = "$in"
	opContains = "$contains"
	opEmpty    = "empty"
)

var orderOps = map[string]string{"$gte": ">=", "$lte": "<=", "$gt": ">", "$lt": "<"}

// textOps are the names column filters use for a match that ignores case; a
// custom text is always matched that way.
var textOps = map[string]string{"$ieq": opIs, "$ine": opIsNot}

// Filter reads the condition a client sent under name. A plain value is
// "equals", null is "has no value", and an object names operators as a filter
// on a column does, with $contains for text.
func (fields Fields) Filter(name string, raw any) (Filter, error) {
	key, ok := KeyOf(name)
	f, found := fields.find(key)
	if !ok || !found || f.Retired {
		return Filter{}, Unknown(name)
	}
	out := Filter{Key: key}
	ops, isObject := raw.(map[string]any)
	if !isObject {
		ops = map[string]any{opIs: raw}
	}
	if len(ops) == 0 {
		return out, apperr.BadRequest("the filter on " + f.Label + " has no condition")
	}
	names := make([]string, 0, len(ops))
	for op := range ops {
		names = append(names, op)
	}
	slices.Sort(names)
	for _, op := range names {
		test, err := f.test(op, ops[op])
		if err != nil {
			return out, err
		}
		out.Tests = append(out.Tests, test)
	}
	return out, nil
}

func (f Field) test(op string, raw any) (Test, error) {
	test := Test{Op: op, Type: f.Type}
	if plain, ok := textOps[op]; ok && (f.Type == Text || f.Type == Choice) {
		test.Op = plain
	}
	_, ordered := orderOps[op]
	switch {
	case test.Op == opIs, test.Op == opIsNot, test.Op == opOneOf:
	case op == opContains && f.Type == Text:
	case ordered && (f.Type == Number || f.Type == Date):
	default:
		return test, apperr.BadRequest(fmt.Sprintf("a filter on %s cannot use %q", f.Label, op))
	}
	values := []any{raw}
	if op == opOneOf {
		list, ok := raw.([]any)
		if !ok || len(list) == 0 || len(list) > maxFilterValues {
			return test, apperr.BadRequest(fmt.Sprintf("the filter on %s needs a list of 1 to %d values", f.Label, maxFilterValues))
		}
		values = list
	}
	for _, v := range values {
		value, err := f.filterValue(v)
		if err != nil {
			return test, err
		}
		if value == nil {
			if test.Op != opIs {
				return test, apperr.BadRequest("the filter on " + f.Label + " has no value")
			}
			return Test{Op: opEmpty, Type: f.Type}, nil
		}
		test.Values = append(test.Values, value)
	}
	return test, nil
}

// filterValue is what a record would store for raw. A choice that has been
// taken off the list is still searched for, since records may hold it.
func (f Field) filterValue(raw any) (any, error) {
	value, err := f.value(raw)
	if err != nil && f.Type == Choice {
		f.Type = Text
		return f.value(raw)
	}
	return value, err
}

// SQL is the filter's condition. bind adds a parameter to the query and
// returns its placeholder: the key and every value go through it.
func (f Filter) SQL(bind func(any) string) (string, error) {
	parts := make([]string, 0, len(f.Tests))
	for _, test := range f.Tests {
		part, err := f.testSQL(test, bind)
		if err != nil {
			return "", err
		}
		parts = append(parts, part)
	}
	return "(" + strings.Join(parts, " AND ") + ")", nil
}

func (f Filter) testSQL(test Test, bind func(any) string) (string, error) {
	asText := func() string { return Column + " ->> " + bind(f.Key) + "::text" }
	switch {
	case test.Op == opEmpty:
		return asText() + " IS NULL", nil
	case test.Op == opContains:
		return fmt.Sprintf("strpos(lower(%s), lower(%s::text)) > 0", asText(), bind(test.Values[0])), nil
	case orderOps[test.Op] != "":
		value, err := json.Marshal(test.Values[0])
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s -> %s::text %s %s::jsonb", Column, bind(f.Key), orderOps[test.Op], bind(string(value))), nil
	case test.Type == Text:
		values := make([]string, len(test.Values))
		for i, v := range test.Values {
			values[i] = strings.ToLower(fmt.Sprint(v))
		}
		if test.Op == opIsNot {
			return fmt.Sprintf("lower(%s) IS DISTINCT FROM %s::text", asText(), bind(values[0])), nil
		}
		return fmt.Sprintf("lower(%s) = ANY(%s::text[])", asText(), bind(values)), nil
	}
	is := make([]string, len(test.Values))
	for i, v := range test.Values {
		value, err := json.Marshal(map[string]any{f.Key: v})
		if err != nil {
			return "", err
		}
		is[i] = Column + " @> " + bind(string(value)) + "::jsonb"
	}
	one := "(" + strings.Join(is, " OR ") + ")"
	if test.Op == opIsNot {
		return "NOT " + one, nil
	}
	// The index on the column leaves out the records with no custom values, so
	// the query has to say it wants none of them.
	return one + " AND " + Column + " <> '{}'::jsonb", nil
}

// SortSQL is the expression that orders a list by one custom value, whose key
// is the parameter param.
func SortSQL(columnPrefix, param string) string {
	return columnPrefix + Column + " -> " + param + "::text"
}
