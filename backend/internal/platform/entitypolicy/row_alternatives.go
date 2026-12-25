package entitypolicy

import (
	"fmt"
	"slices"
	"strings"
)

// RowAlternativesKey is the filter key a caller's record scope is written
// under when it takes more than one condition: a row is listed when it matches
// at least one of the RowAlternatives. Only the server writes it; the filter
// compilers read the value by its Go type, which no request body decodes to.
const RowAlternativesKey = "__row_scope"

// RowAlternatives are filter maps of which a row must match at least one, each
// in full. A value is a string, an {"$in": [...]} list, or nil for "not set".
type RowAlternatives []map[string]any

// SQL renders the alternatives as one parenthesised condition. column writes a
// column name and arg binds a value and returns its placeholder. An
// alternative without a condition matches nothing, so a scope that lost its
// conditions on the way never becomes "every row".
func (a RowAlternatives) SQL(column func(string) (string, error), arg func(any) string) (string, error) {
	if len(a) == 0 {
		return "FALSE", nil
	}
	alternatives := make([]string, len(a))
	for i, row := range a {
		if len(row) == 0 {
			alternatives[i] = "FALSE"
			continue
		}
		tests := make([]string, 0, len(row))
		for _, key := range sortedKeys(row) {
			col, err := column(key)
			if err != nil {
				return "", err
			}
			test, err := rowTestSQL(col, row[key], arg)
			if err != nil {
				return "", fmt.Errorf("record scope on %s: %w", key, err)
			}
			tests = append(tests, test)
		}
		alternatives[i] = "(" + strings.Join(tests, " AND ") + ")"
	}
	return "(" + strings.Join(alternatives, " OR ") + ")", nil
}

func rowTestSQL(col string, value any, arg func(any) string) (string, error) {
	switch v := value.(type) {
	case nil:
		return "COALESCE(" + col + "::text, '') = ''", nil
	case string:
		if v == "-no-owner-" {
			return "FALSE", nil
		}
		return col + " = " + arg(v), nil
	case map[string]any:
		values, ok := v["$in"].([]any)
		if !ok || len(v) != 1 {
			break
		}
		filtered := make([]any, 0, len(values))
		for _, one := range values {
			if s, ok := one.(string); ok && s == "-no-owner-" {
				continue
			}
			filtered = append(filtered, one)
		}
		if len(filtered) == 0 {
			return "FALSE", nil
		}
		placeholders := make([]string, len(filtered))
		for i, one := range filtered {
			placeholders[i] = arg(one)
		}
		return col + " IN (" + strings.Join(placeholders, ", ") + ")", nil
	}
	return "", fmt.Errorf("unsupported value %T", value)
}

// Columns are the columns the alternatives name, sorted.
func (a RowAlternatives) Columns() []string {
	var out []string
	for _, row := range a {
		for key := range row {
			if !slices.Contains(out, key) {
				out = append(out, key)
			}
		}
	}
	slices.Sort(out)
	return out
}

// Matches reports whether a loaded row meets at least one alternative.
func (a RowAlternatives) Matches(row map[string]any) bool {
	return slices.ContainsFunc(a, func(alternative map[string]any) bool {
		if len(alternative) == 0 {
			return false
		}
		for key, want := range alternative {
			got := ""
			if v := row[key]; v != nil {
				got = strings.TrimSpace(fmt.Sprint(v))
			}
			switch w := want.(type) {
			case nil:
				if got != "" {
					return false
				}
			case string:
				if got != w {
					return false
				}
			case map[string]any:
				values, _ := w["$in"].([]any)
				if !slices.ContainsFunc(values, func(v any) bool { return got != "" && got == fmt.Sprint(v) }) {
					return false
				}
			default:
				return false
			}
		}
		return true
	})
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	slices.Sort(out)
	return out
}
