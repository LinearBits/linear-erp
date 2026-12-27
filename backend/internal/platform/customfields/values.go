package customfields

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Fields are the definitions of one record type in one company.
type Fields []Field

func (fields Fields) find(key string) (Field, bool) {
	i := slices.IndexFunc(fields, func(f Field) bool { return f.Key == key })
	if i < 0 {
		return Field{}, false
	}
	return fields[i], true
}

// Snapshot is what a record held at an earlier time. Written to the
// custom_fields column it restores those values: a field the record had none
// for is emptied, and retired fields stay as they are.
type Snapshot map[string]any

// Values reads what a payload carries for the custom_fields column.
func Values(raw any) (map[string]any, error) {
	switch v := raw.(type) {
	case nil:
		return nil, nil
	case map[string]any:
		return v, nil
	case Snapshot:
		return v, nil
	case json.RawMessage:
		return decodeValues(v)
	case []byte:
		return decodeValues(v)
	case string:
		return decodeValues([]byte(v))
	}
	return nil, errNotAnObject
}

var errNotAnObject = fieldError(Column, "custom_fields must be an object of field keys and values")

func decodeValues(raw []byte) (map[string]any, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, nil
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		return nil, errNotAnObject
	}
	return out, nil
}

// ForCreate checks the values a new record is written with and returns them as
// they are stored. Every required field needs a value.
func (fields Fields) ForCreate(values map[string]any) (map[string]any, error) {
	patch, err := fields.ForUpdate(values)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	for key, value := range patch {
		if value != nil {
			out[key] = value
		}
	}
	for _, f := range fields {
		if f.Required && !f.Retired && out[f.Key] == nil {
			return nil, fieldError(f.Name(), f.Label+" is required")
		}
	}
	return out, nil
}

// ForUpdate checks the values an edit sets and returns them as they are
// stored, nil for one it empties. Fields it does not name keep their value.
func (fields Fields) ForUpdate(values map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(values))
	for key, raw := range values {
		f, ok := fields.find(key)
		if !ok {
			return nil, fieldError(Column, fmt.Sprintf("there is no field %q on this record", key))
		}
		if f.Retired {
			return nil, fieldError(f.Name(), f.Label+" is no longer in use. Reload the page and save again")
		}
		value, err := f.value(raw)
		if err != nil {
			return nil, err
		}
		if value == nil && f.Required {
			return nil, fieldError(f.Name(), f.Label+" is required")
		}
		out[key] = value
	}
	return out, nil
}

// Restore is the edit that puts a record back to snapshot. A value its field
// no longer takes (a choice since removed) is left as the record has it now.
func (fields Fields) Restore(snapshot Snapshot) map[string]any {
	out := map[string]any{}
	for _, f := range fields {
		if f.Retired {
			continue
		}
		if value, err := f.value(snapshot[f.Key]); err == nil {
			out[f.Key] = value
		}
	}
	return out
}

// Stored is values as their fields store them. One that no field takes is left
// as it came: the save refuses it.
func (fields Fields) Stored(values map[string]any) map[string]any {
	out := make(map[string]any, len(values))
	for key, raw := range values {
		out[key] = raw
		if f, ok := fields.find(key); ok {
			if value, err := f.value(raw); err == nil {
				out[key] = value
			}
		}
	}
	return out
}

// value is raw as the field stores it: nil for nothing, else a string, a
// number or a bool. Text forms are taken too, since a file has nothing else.
func (f Field) value(raw any) (any, error) {
	if text, ok := raw.(string); ok {
		if text = strings.TrimSpace(text); text == "" {
			return nil, nil
		}
		raw = text
	}
	if raw == nil {
		return nil, nil
	}
	switch f.Type {
	case Number:
		return f.number(raw)
	case Date:
		text, ok := raw.(string)
		if !ok {
			return nil, f.wrong("needs a date such as 2026-03-31")
		}
		day, err := time.Parse(time.DateOnly, text)
		if err != nil || day.Year() < 1000 {
			return nil, f.wrong("needs a date such as 2026-03-31")
		}
		return day.Format(time.DateOnly), nil
	case YesNo:
		return f.yesNo(raw)
	case Choice:
		text, ok := asText(raw)
		i := slices.IndexFunc(f.Options, func(option string) bool { return strings.EqualFold(option, text) })
		if !ok || i < 0 {
			return nil, f.wrong("must be one of: " + strings.Join(f.Options, ", "))
		}
		return f.Options[i], nil
	default:
		text, ok := asText(raw)
		if !ok || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			return nil, f.wrong("needs text")
		}
		if utf8.RuneCountInString(text) > maxText {
			return nil, f.wrong(fmt.Sprintf("can hold up to %d characters", maxText))
		}
		return text, nil
	}
}

func (f Field) wrong(why string) error { return fieldError(f.Name(), f.Label+" "+why) }

func (f Field) number(raw any) (any, error) {
	var n float64
	switch v := raw.(type) {
	case string:
		parsed, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return nil, f.wrong("needs a number")
		}
		n = parsed
	default:
		text, ok := asText(raw)
		parsed, err := strconv.ParseFloat(text, 64)
		if !ok || err != nil {
			return nil, f.wrong("needs a number")
		}
		n = parsed
	}
	if math.IsNaN(n) || math.Abs(n) >= maxAbsolute {
		return nil, f.wrong("needs a number of up to 15 digits")
	}
	return n, nil
}

func (f Field) yesNo(raw any) (any, error) {
	switch v := raw.(type) {
	case bool:
		return v, nil
	case string:
		switch strings.ToLower(v) {
		case "yes", "y", "true", "1", "نعم":
			return true, nil
		case "no", "n", "false", "0", "لا":
			return false, nil
		}
	}
	return nil, f.wrong("needs yes or no")
}

// asText is a string, or a number of a JSON body or a spreadsheet as people
// write it.
func asText(raw any) (string, bool) {
	switch v := raw.(type) {
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	case int, int32, int64:
		return fmt.Sprint(v), true
	}
	return "", false
}

// AskedOf is fs without the demand for a required field its writer may not
// write: a person whose role does not show them a field cannot be asked for it.
func (fs Fields) AskedOf(mayWrite func(Field) bool) Fields {
	out := slices.Clone(fs)
	for i, f := range out {
		out[i].Required = f.Required && mayWrite(f)
	}
	return out
}

// Changed names the custom values that differ between two states of a record,
// as fields of the record, with what each is afterwards.
func Changed(before, after any) map[string]any {
	was, _ := before.(map[string]any)
	is, _ := after.(map[string]any)
	out := map[string]any{}
	for key, value := range is {
		if old, had := was[key]; !had || !reflect.DeepEqual(old, value) {
			out[Prefix+key] = value
		}
	}
	for key := range was {
		if _, has := is[key]; !has {
			out[Prefix+key] = nil
		}
	}
	return out
}

// Unknown is the refusal of a filter or sort on a field that is not there.
func Unknown(name string) error {
	return apperr.BadRequest(fmt.Sprintf("there is no field %q on this record", name))
}
