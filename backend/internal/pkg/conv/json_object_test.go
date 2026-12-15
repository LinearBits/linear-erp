package conv

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestJSONObject(t *testing.T) {
	want := map[string]any{"deduct_pay": true}
	for name, in := range map[string]any{
		"map":         want,
		"string":      `{"deduct_pay": true}`,
		"bytes":       []byte(`{"deduct_pay":true}`),
		"raw message": json.RawMessage(` {"deduct_pay":true} `),
	} {
		got, err := JSONObject(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, %v; want %v", name, got, err, want)
		}
	}
	for name, in := range map[string]any{
		"nil":        nil,
		"blank":      "  ",
		"empty raw":  json.RawMessage(nil),
		"json null":  []byte("null"),
		"empty byte": []byte{},
	} {
		if got, err := JSONObject(in); got != nil || err != nil {
			t.Errorf("%s: got %v, %v; want nothing stored", name, got, err)
		}
	}
	if _, err := JSONObject(json.RawMessage(`[1]`)); !errors.Is(err, ErrNotJSONObject) {
		t.Errorf("array: err = %v, want ErrNotJSONObject", err)
	}
	for name, in := range map[string]any{
		"malformed":   `{"a":`,
		"bad bytes":   []byte(`nope`),
		"other types": 42,
	} {
		if got, err := JSONObject(in); got != nil || err == nil {
			t.Errorf("%s: got %v, %v; want an error", name, got, err)
		}
	}
}
