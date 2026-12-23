package itemcode

import "testing"

func TestTidy(t *testing.T) {
	stored := map[string]any{FieldCode: "0901.21", FieldList: "hs"}
	for _, tc := range []struct {
		name         string
		data, stored map[string]any
		code, list   any
		refused      bool
	}{
		{name: "a code of a list", data: map[string]any{FieldCode: " 090121 ", FieldList: "HS"}, code: "090121", list: "hs"},
		{name: "a code alone is the business's own", data: map[string]any{FieldCode: "A-7"}, code: "A-7", list: Other},
		{name: "a new code of the stored list", data: map[string]any{FieldCode: "0902"}, stored: stored, code: "0902", list: "hs"},
		{name: "a new code the stored list does not have", data: map[string]any{FieldCode: "tea"}, stored: stored, refused: true},
		{name: "a new list for the stored code", data: map[string]any{FieldList: "cpv"}, stored: stored, refused: true},
		{name: "no code, no list", data: map[string]any{FieldCode: "", FieldList: "hs"}, stored: stored},
		{name: "a list nobody knows", data: map[string]any{FieldCode: "1", FieldList: "eclass"}, refused: true},
		{name: "a CPV code with its check digit", data: map[string]any{FieldCode: "15861000-1", FieldList: "cpv"}, code: "15861000-1", list: "cpv"},
		{name: "half a UNSPSC code", data: map[string]any{FieldCode: "5020", FieldList: "unspsc"}, refused: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := Tidy(tc.data, tc.stored)
			if (err != nil) != tc.refused {
				t.Fatalf("Tidy: %v", err)
			}
			if !tc.refused && (tc.data[FieldCode] != tc.code || tc.data[FieldList] != tc.list) {
				t.Fatalf("got %v", tc.data)
			}
		})
	}
	other := map[string]any{"name": "Tea"}
	if err := Tidy(other, nil); err != nil || len(other) != 1 {
		t.Fatalf("a write of neither must be left alone, got %v %v", other, err)
	}
}

func TestListID(t *testing.T) {
	for name, want := range map[string]string{"hs": "HS", "cpv": "STI", "unspsc": "TST", "other": "ZZZ", "": "ZZZ"} {
		if got := ListID(name); got != want {
			t.Fatalf("ListID(%q) = %q, want %q", name, got, want)
		}
	}
}
