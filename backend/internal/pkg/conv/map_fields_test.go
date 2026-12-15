package conv

import "testing"

func TestFirstString(t *testing.T) {
	row := map[string]any{"user_id": "  u1 ", "userId": "u2", "blank": "  "}
	if got := FirstString(row, "missing", "blank"); got != "" {
		t.Fatalf("got %q", got)
	}
	if got := FirstString(row, "user_id"); got != "u1" {
		t.Fatalf("got %q", got)
	}
	if got := FirstString(row, "blank", "userId", "user_id"); got != "u2" {
		t.Fatalf("got %q", got)
	}
}

func TestToStructResultAndToSingleMapRoundTrip(t *testing.T) {
	type row struct {
		A int    `json:"a"`
		B string `json:"b"`
	}
	v, err := ToStructResult[row](map[string]any{"a": 1, "b": "x"})
	if err != nil || v.A != 1 || v.B != "x" {
		t.Fatalf("ToStructResult = %+v, %v", v, err)
	}
	rows, err := ToStructResult[[]row]([]map[string]any{{"a": 2}, {"a": 3}})
	if err != nil || len(rows) != 2 || rows[1].A != 3 {
		t.Fatalf("ToStructResult slice = %+v, %v", rows, err)
	}
	m, err := ToSingleMap(v)
	if err != nil || m["b"] != "x" {
		t.Fatalf("ToSingleMap = %v, %v", m, err)
	}
}
