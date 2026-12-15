package conv

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// ErrNotJSONObject is JSONObject's error for JSON that is valid but not an
// object (an array, a number, a quoted string).
var ErrNotJSONObject = errors.New("not a JSON object")

// JSONObject reads a JSON object column (raw_payload, settings) in every form
// a row hands it over: an already decoded map, or its JSON text as a string,
// []byte or json.RawMessage. Nothing stored (nil, blank text, JSON null) is a
// nil map and no error. Text that is malformed or not an object, and any
// other type, return a nil map and an error; callers that only read optional
// keys may ignore it.
func JSONObject(v any) (map[string]any, error) {
	var data []byte
	switch val := v.(type) {
	case nil:
		return nil, nil
	case map[string]any:
		return val, nil
	case string:
		data = []byte(val)
	case []byte:
		data = val
	case json.RawMessage:
		data = val
	default:
		return nil, fmt.Errorf("JSON object has type %T", v)
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		return nil, nil
	}
	if data[0] != '{' && json.Valid(data) {
		return nil, ErrNotJSONObject
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("decode JSON object: %w", err)
	}
	return out, nil
}
