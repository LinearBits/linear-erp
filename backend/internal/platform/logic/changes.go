package logic

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"
)

// FieldChange is one field a step of a decision changed. Before is what the
// step was given, nothing where the field is new. A field inside a record is
// named as the column of a table that reads it: "product.price".
type FieldChange struct {
	Field  string `json:"field"`
	Before any    `json:"before,omitempty"`
	After  any    `json:"after"`
}

const (
	// maxChanges is how many changes of one step are listed.
	maxChanges = 40
	// maxShown is the length of the longest text, and of the longest list
	// written as JSON, that a change shows whole.
	maxShown = 200
)

// Changes lists what after says otherwise than before, by name. A field that
// after does not have is not listed: a step may answer less than it was given.
func Changes(before, after map[string]any) []FieldChange {
	return changesIn("", before, after, nil)
}

func changesIn(record string, before, after map[string]any, found []FieldChange) []FieldChange {
	for _, name := range slices.Sorted(maps.Keys(after)) {
		was, is := before[name], after[name]
		// "$" names what the engine keeps for itself.
		if strings.HasPrefix(name, "$") || sameValue(was, is) {
			continue
		}
		if fields, ok := is.(map[string]any); ok && len(fields) > 0 {
			had, _ := was.(map[string]any)
			found = changesIn(record+name+".", had, fields, found)
			continue
		}
		if len(found) == maxChanges {
			break
		}
		found = append(found, FieldChange{Field: record + name, Before: brief(was), After: brief(is)})
	}
	return found
}

func sameValue(a, b any) bool {
	if a == nil || b == nil {
		return a == b
	}
	if text, ok := a.(string); ok {
		other, isText := b.(string)
		return isText && text == other
	}
	// A number is the same whatever type it has.
	one, oneErr := json.Marshal(a)
	other, otherErr := json.Marshal(b)
	return oneErr == nil && otherErr == nil && bytes.Equal(one, other)
}

// brief is a value as a change shows it: a long text is cut, and a long list
// says how much it holds.
func brief(value any) any {
	if text, ok := value.(string); ok {
		if utf8.RuneCountInString(text) <= maxShown {
			return text
		}
		return string([]rune(text)[:maxShown]) + "…"
	}
	held := reflect.ValueOf(value)
	switch held.Kind() {
	case reflect.Slice, reflect.Array, reflect.Map:
	default:
		return value
	}
	if raw, err := json.Marshal(value); err == nil && len(raw) <= maxShown {
		return value
	}
	if held.Kind() == reflect.Map {
		return fmt.Sprintf("%d fields", held.Len())
	}
	return fmt.Sprintf("%d entries", held.Len())
}
