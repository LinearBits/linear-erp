package maps

import "testing"

func TestChangedFieldsAndDiff(t *testing.T) {
	m1 := map[string]any{"a": 1}
	m2 := map[string]any{"a": 2}
	if len(ChangedFields(m1, m2)) == 0 {
		t.Fail()
	}
}
