package maps

import (
	"reflect"
)

// ChangedFields returns a list of keys that have different values between the two maps.
// It only considers keys present in the 'after' map.
func ChangedFields(before, after map[string]any) []string {
	var out []string
	for k, v := range after {
		old := before[k]
		if !reflect.DeepEqual(old, v) {
			out = append(out, k)
		}
	}
	return out
}

// DiffResult represents the old and new values of a changed field.
type DiffResult struct {
	Old any `json:"old"`
	New any `json:"new"`
}

// Diff returns a map of keys that have different values between 'before' and 'after'.
// Each key maps to a DiffResult containing both values.
func Diff(before, after map[string]any) map[string]DiffResult {
	out := make(map[string]DiffResult)
	for k, v := range after {
		old := before[k]
		if !reflect.DeepEqual(old, v) {
			out[k] = DiffResult{Old: old, New: v}
		}
	}
	return out
}
