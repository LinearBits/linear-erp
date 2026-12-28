package nodes

import (
	"encoding"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// The Coerce* helpers never fail: a value they cannot convert becomes the zero
// value. Nodes that must tell "absent or invalid" from a real zero use the To*
// helpers in values.go, which the Coerce* helpers are built on.

// CoerceString renders any value as text: text as it is, numbers and booleans
// as ToString writes them, null as the empty string, objects and arrays as
// compact JSON.
//
// A typed Go value that reached a node without passing through JSON (an event
// payload built in process) is written as the text it stands for, never as a
// quoted JSON string: an error is its message, a time is RFC 3339, a UUID or a
// value of a named string type is its characters, a pointer is what it points
// to. A node comparing such a value with text an author typed sees the same
// characters either way.
func CoerceString(v any) string {
	switch text := v.(type) {
	case nil:
		return ""
	case string:
		return text
	}
	if text, ok := ownText(v); ok {
		return text
	}
	if text, ok := ToString(v); ok {
		return text
	}
	encoded, err := EncodeJSON(v, false)
	if err != nil {
		return fmt.Sprint(v)
	}
	return jsonAsText(encoded)
}

// ownText returns the text of a value that knows how to write itself: the
// message of an error, the text form of an encoding.TextMarshaler (time.Time,
// uuid.UUID) or of a fmt.Stringer. A nil pointer is null, so it is empty text,
// and its methods are never called.
func ownText(v any) (string, bool) {
	if _, isNumber := v.(json.Number); isNumber {
		return "", false
	}
	if rv := reflect.ValueOf(v); rv.Kind() == reflect.Pointer && rv.IsNil() {
		return "", true
	}
	if err, ok := v.(error); ok {
		return err.Error(), true
	}
	if marshaler, ok := v.(encoding.TextMarshaler); ok {
		if text, err := marshaler.MarshalText(); err == nil {
			return string(text), true
		}
	}
	if stringer, ok := v.(fmt.Stringer); ok {
		return stringer.String(), true
	}
	return "", false
}

// jsonAsText reads encoded JSON the way a node sees it once it is decoded
// again: a string without its quotes, null as empty text, anything else as
// the JSON it is.
func jsonAsText(encoded string) string {
	if encoded == "null" {
		return ""
	}
	var text string
	if strings.HasPrefix(encoded, `"`) && json.Unmarshal([]byte(encoded), &text) == nil {
		return text
	}
	return encoded
}

// CoerceFloat64 reads a number as ToNumber does, and additionally accepts
// booleans (1 and 0) and text wrapped in quotes. Anything else is 0.
func CoerceFloat64(v any) float64 {
	switch x := v.(type) {
	case bool:
		if x {
			return 1
		}
		return 0
	case string:
		v = strings.Trim(strings.TrimSpace(x), `"'`)
	}
	n, _ := ToNumber(v)
	return n
}

// CoerceBool reads a boolean as ToBool does, and additionally accepts text
// wrapped in quotes. Anything else is false.
func CoerceBool(v any) bool {
	if s, ok := v.(string); ok {
		v = strings.Trim(s, `"' `)
	}
	b, _ := ToBool(v)
	return b
}

// CoerceMap attempts to coerce a value into a map[string]any.
// It handles raw maps and parses stringified JSON structures automatically.
func CoerceMap(v any) map[string]any {
	if v == nil {
		return nil
	}
	if m, ok := v.(map[string]any); ok {
		return m
	}
	// Support cases where map[any]any was produced (e.g. from yaml or generic parsers)
	if m, ok := v.(map[any]any); ok {
		res := make(map[string]any, len(m))
		for k, val := range m {
			res[fmt.Sprintf("%v", k)] = val
		}
		return res
	}
	// Parse stringified JSON automatically
	if s, ok := v.(string); ok {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" || trimmed == "null" {
			return nil
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(trimmed), &m); err == nil {
			return m
		}
	}
	return nil
}

// ObjectInput reads an input that holds a JSON object or the JSON text of one.
// An unset input (null, empty text) is nil. Anything else that is not an
// object is an error naming the input: such an input is often text with
// values filled in from the run, and text that no longer parses must not be
// read as "nothing given", which lists every record where filters were meant
// and evaluates the event payload where a record was.
func ObjectInput(raw any, name string) (map[string]any, error) {
	if object := CoerceMap(raw); object != nil {
		return object, nil
	}
	if text, isText := raw.(string); raw == nil || (isText && slices.Contains([]string{"", "null"}, strings.TrimSpace(text))) {
		return nil, nil
	}
	return nil, fmt.Errorf("%s must be a JSON object", name)
}

// EventPayload returns what this run was told of its record: the payload of the
// ERP event that started it, or the record somebody started it for. It is nil
// for a run about no record.
func EventPayload(env any) map[string]any {
	runtime, ok := env.(Env)
	if !ok {
		return nil
	}
	if runtime.ERPTrigger != nil {
		return runtime.ERPTrigger.Payload
	}
	return runtime.Record
}

// CoerceSlice attempts to coerce a value into an []any.
// It handles raw slices and parses stringified JSON arrays automatically.
func CoerceSlice(v any) []any {
	if v == nil {
		return nil
	}
	if s, ok := v.([]any); ok {
		return s
	}
	// Parse stringified JSON automatically
	if s, ok := v.(string); ok {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" || trimmed == "null" {
			return nil
		}
		var arr []any
		if err := json.Unmarshal([]byte(trimmed), &arr); err == nil {
			return arr
		}
	}
	return nil
}

// ValidateHTTPURL accepts only http and https URLs that include a host.
// field is the caller-facing name used in error text, such as "airflowUrl".
func ValidateHTTPURL(rawURL, field string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid %s: %w", field, err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("invalid %s scheme %q: only http and https are permitted", field, parsed.Scheme)
	}
	if parsed.Host == "" {
		return fmt.Errorf("invalid %s: missing host", field)
	}
	return nil
}

// ErrorText is the message a node reports for an error the ERP returned: the
// plain sentence of a client error ("Product with id … not found"), without
// the code and kind the error carries for logs; any other error as it is.
func ErrorText(err error) string {
	if apperr.IsClientStatus(err) {
		if message := apperr.ClientMessage(err); message != "" && message != "operation_failed" {
			return message
		}
	}
	return err.Error()
}
