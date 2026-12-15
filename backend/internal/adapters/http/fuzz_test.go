package http

import (
	"encoding/json"
	"testing"
)

// FuzzJSONMapDecode ensures decoding JSON into map[string]any does not panic.
func FuzzJSONMapDecode(f *testing.F) {
	seeds := [][]byte{
		[]byte(`{}`),
		[]byte(`{"a":1,"b":"x"}`),
		[]byte(`{"nested":{"deep":true}}`),
		[]byte(`{"arr":[1,2,3]}`),
		[]byte(`{"unicode":"日本語"}`),
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var m map[string]any
		_ = json.Unmarshal(data, &m)
		// We only care that it doesn't panic.
	})
}
