package repository

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

func declaredFieldTypeFromAdvancedRule(rule map[string]any) string {
	for _, k := range []string{"fieldType", "field_type"} {
		if s, ok := rule[k].(string); ok {
			ft := strings.ToLower(strings.TrimSpace(s))
			if ft != "" {
				return ft
			}
		}
	}
	return ""
}

func isTruthyFieldTypeHint(h string) bool {
	switch strings.ToLower(strings.TrimSpace(h)) {
	case "boolean", "bool":
		return true
	default:
		return false
	}
}

func isNumericFieldTypeHint(h string) bool {
	switch strings.ToLower(strings.TrimSpace(h)) {
	case "number", "numeric", "integer", "int", "float", "double", "decimal":
		return true
	default:
		return false
	}
}

func coerceComparableBool(value any, fieldTypeHint string) (bool, bool) {
	if b, ok := value.(bool); ok {
		return b, true
	}
	if !isTruthyFieldTypeHint(fieldTypeHint) {
		return false, false
	}
	s := strings.TrimSpace(fmt.Sprint(value))
	if strings.EqualFold(s, "null") || s == "<nil>" {
		return false, false
	}
	switch strings.ToLower(s) {
	case "true", "t", "1", "yes", "on":
		return true, true
	case "false", "f", "0", "no", "off":
		return false, true
	default:
		return false, false
	}
}

func coerceComparableFloat(value any, fieldTypeHint string) (float64, bool) {
	switch t := value.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case int32:
		return float64(t), true
	case uint64:
		return float64(t), true
	case uint:
		return float64(t), true
	}
	if !isNumericFieldTypeHint(fieldTypeHint) {
		return 0, false
	}
	s := strings.TrimSpace(fmt.Sprint(value))
	if s == "" || strings.EqualFold(s, "null") || strings.EqualFold(s, "<nil>") {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

func toStringSlice(v any) []string {
	switch val := v.(type) {
	case []string:
		return val
	case []any:
		out := make([]string, 0, len(val))
		for _, item := range val {
			s := strings.TrimSpace(fmt.Sprint(item))
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		s := strings.TrimSpace(val)
		if s == "" {
			return nil
		}
		return []string{s}
	default:
		return nil
	}
}

// sortStrings sorts a string slice in-place using the standard library.
func sortStrings(ss []string) {
	sort.Strings(ss)
}
