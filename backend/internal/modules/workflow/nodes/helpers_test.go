package nodes

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Values of these types reach nodes from event payloads built in process.
type orderStatus string

type documentID [2]byte

func (id documentID) MarshalText() ([]byte, error) {
	return []byte{'D', '-', '0' + id[0], '0' + id[1]}, nil
}

type warehouse struct{ code int }

func (w warehouse) String() string { return "WH" + string(rune('0'+w.code)) }

func TestCoerceString(t *testing.T) {
	tests := []struct {
		input    any
		expected string
	}{
		{nil, ""},
		{"hello", "hello"},
		{123, "123"},
		{123.45, "123.45"},
		{true, "true"},
		{false, "false"},
		{map[string]any{"a": 1}, `{"a":1}`},
		{[]any{1, 2}, `[1,2]`},
		// Numbers decoded from JSON are float64: none of them may come out in
		// exponent notation.
		{float64(1234567), "1234567"},
		{1234567.89, "1234567.89"},
		{float64(1e6), "1000000"},
		{1703500200000.0, "1703500200000"},
		{0.00001234, "0.00001234"},
		{float32(2.5), "2.5"},
		// Go integers keep every digit: a 64-bit identifier must not be rounded
		// through a float64.
		{int64(9007199254740993), "9007199254740993"},
		{uint64(18446744073709551615), "18446744073709551615"},
		{json.Number("9007199254740993"), "9007199254740993"},
		{json.Number("12.50"), "12.5"},
		// Nested numbers are written by the JSON encoder, which never used an
		// exponent for these; typed Go values are JSON too, not Go syntax.
		{map[string]any{"total": 1234567.89}, `{"total":1234567.89}`},
		{[]string{"a", "b"}, `["a","b"]`},
		{map[string]string{"k": "v"}, `{"k":"v"}`},
		{map[string]any{"html": "<b>&</b>"}, `{"html":"<b>&</b>"}`},
		{float32(12.34), "12.34"},
	}

	for _, tt := range tests {
		got := CoerceString(tt.input)
		if got != tt.expected {
			t.Errorf("CoerceString(%#v) = %q; expected %q", tt.input, got, tt.expected)
		}
	}
}

// A typed Go value that never went through JSON is the text it stands for. It
// used to be written as JSON, which put quotes around a status or an id (so it
// no longer equalled the text an author compares it with) and turned an error
// into "{}".
func TestCoerceStringWritesTypedValuesAsTheirText(t *testing.T) {
	text := "x"
	when := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	var noText *string
	var noTime *time.Time
	tests := []struct {
		name     string
		input    any
		expected string
	}{
		{"named string", orderStatus("active"), "active"},
		{"text marshaler", documentID{4, 2}, "D-42"},
		{"time", when, "2026-10-05T12:00:00Z"},
		{"time pointer", &when, "2026-10-05T12:00:00Z"},
		{"string pointer", &text, "x"},
		{"nil string pointer", noText, ""},
		{"nil time pointer", noTime, ""},
		{"error", errors.New("boom"), "boom"},
		{"stringer", warehouse{code: 3}, "WH3"},
		{"duration", 1500 * time.Millisecond, "1.5s"},
		{"raw JSON string", json.RawMessage(`"quoted"`), "quoted"},
		{"raw JSON object", json.RawMessage(`{"a": 1}`), `{"a":1}`},
		{"bytes", []byte("hi"), "aGk="},
		{"nil slice", []string(nil), ""},
		{"text with quotes", orderStatus(`say "hi"`), `say "hi"`},
	}
	for _, tt := range tests {
		if got := CoerceString(tt.input); got != tt.expected {
			t.Errorf("%s: CoerceString(%#v) = %q; expected %q", tt.name, tt.input, got, tt.expected)
		}
	}
	if CoerceString(orderStatus("active")) != CoerceString("active") {
		t.Error("a typed status must equal the text an author compares it with")
	}
}

func TestCoerceFloat64(t *testing.T) {
	tests := []struct {
		input    any
		expected float64
	}{
		{nil, 0.0},
		{12.34, 12.34},
		{float32(12.34), 12.34000015258789}, // standard float32 precision loss
		{int(12), 12.0},
		{int64(12), 12.0},
		{int32(12), 12.0},
		{json.Number("45.67"), 45.67},
		{" 78.90 ", 78.90},
		{`"78.90"`, 78.90},
		{true, 1.0},
		{false, 0.0},
		{"invalid", 0.0},
		{"NaN", 0.0},
		{"Infinity", 0.0},
		{"0x1p4", 0.0},
		{"1_000", 0.0},
		{uint8(7), 7.0},
	}

	for _, tt := range tests {
		got := CoerceFloat64(tt.input)
		if tt.input == float32(12.34) {
			if got < 12.34 || got > 12.35 {
				t.Errorf("CoerceFloat64(%v) = %v; expected ~12.34", tt.input, got)
			}
		} else if got != tt.expected {
			t.Errorf("CoerceFloat64(%v) = %v; expected %v", tt.input, got, tt.expected)
		}
	}
}

func TestCoerceBool(t *testing.T) {
	tests := []struct {
		input    any
		expected bool
	}{
		{nil, false},
		{true, true},
		{false, false},
		{"true", true},
		{"  True  ", true},
		{`"1"`, true},
		{"yes", true},
		{"no", false},
		{1.0, true},
		{0.0, false},
		{5, true},
		{0, false},
		{json.Number("1"), true},
		{json.Number("0"), false},
		{"FALSE", false},
		{"0", false},
		{"maybe", false},
		{uint8(1), true},
	}

	for _, tt := range tests {
		got := CoerceBool(tt.input)
		if got != tt.expected {
			t.Errorf("CoerceBool(%v) = %v; expected %v", tt.input, got, tt.expected)
		}
	}
}

func TestCoerceMap(t *testing.T) {
	tests := []struct {
		input    any
		expected map[string]any
	}{
		{nil, nil},
		{map[string]any{"a": 1.0}, map[string]any{"a": 1.0}},
		{map[any]any{"b": 2.0}, map[string]any{"b": 2.0}},
		{`{"c": 3.0}`, map[string]any{"c": 3.0}},
		{"invalid", nil},
	}

	for _, tt := range tests {
		got := CoerceMap(tt.input)
		if tt.expected == nil {
			if got != nil {
				t.Errorf("CoerceMap(%v) = %v; expected nil", tt.input, got)
			}
		} else {
			if !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("CoerceMap(%v) = %v; expected %v", tt.input, got, tt.expected)
			}
		}
	}
}

func TestCoerceSlice(t *testing.T) {
	tests := []struct {
		input    any
		expected []any
	}{
		{nil, nil},
		{[]any{1.0, 2.0}, []any{1.0, 2.0}},
		{`[3.0, 4.0]`, []any{3.0, 4.0}},
		{"invalid", nil},
	}

	for _, tt := range tests {
		got := CoerceSlice(tt.input)
		if tt.expected == nil {
			if got != nil {
				t.Errorf("CoerceSlice(%v) = %v; expected nil", tt.input, got)
			}
		} else {
			if !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("CoerceSlice(%v) = %v; expected %v", tt.input, got, tt.expected)
			}
		}
	}
}

func TestValidateHTTPURL(t *testing.T) {
	if err := ValidateHTTPURL("https://airflow.example/api", "airflowUrl"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateHTTPURL("file:///etc/passwd", "tikaUrl"); err == nil || !strings.Contains(err.Error(), `invalid tikaUrl scheme "file"`) {
		t.Fatalf("scheme: %v", err)
	}
	if err := ValidateHTTPURL("http://", "airflowUrl"); err == nil || !strings.Contains(err.Error(), "invalid airflowUrl: missing host") {
		t.Fatalf("host: %v", err)
	}
}

// A condition, a rule or a script that is given nothing to look at looks at the
// record of its run: the event's, else the one somebody started it for.
func TestEventPayload(t *testing.T) {
	order := map[string]any{"total": 12.5}
	for name, tc := range map[string]struct {
		env  any
		want any
	}{
		"an event":              {env: Env{ERPTrigger: &ERPTriggerData{Payload: order}, Record: map[string]any{"total": 1.0}}, want: 12.5},
		"an event of no record": {env: Env{ERPTrigger: &ERPTriggerData{}}},
		"started for a record":  {env: Env{Record: order}, want: 12.5},
		"started for none":      {env: Env{}},
		"no run":                {env: nil},
	} {
		if got := EventPayload(tc.env)["total"]; got != tc.want {
			t.Errorf("%s: the total is %v, want %v", name, got, tc.want)
		}
	}
}
