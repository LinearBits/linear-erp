package crud

import (
	"maps"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// Stringify extracts a string from an interface value.
// Returns "" for nil or non-string values.
func Stringify(v any) string {
	return conv.AsString(v)
}

// ToTime extracts a time.Time from an interface value.
func ToTime(v any) time.Time {
	if t, ok := v.(time.Time); ok {
		return t
	}
	if s, ok := v.(string); ok {
		if t, err := conv.ParseDate(s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// ToTimePtr extracts a *time.Time from an interface value.
func ToTimePtr(v any) *time.Time {
	if v == nil {
		return nil
	}
	t := ToTime(v)
	if t.IsZero() {
		return nil
	}
	return &t
}

// ToBool extracts a bool from an interface value.
func ToBool(v any) bool {
	return conv.ToBool(v)
}

// crudEphemeralResponseKeys are API-only fields set by BeforeCreate hooks; they are
// not persisted as entity columns and must be stripped before repo.Create. A
// client never supplies them (dropClientEphemeralFields): which rules decided a
// record is the server's to say.
var crudEphemeralResponseKeys = []string{
	"used_logic",
	"logic_keys_applied",
	"logic_applied",
}

// dropClientEphemeralFields removes response-only keys from a client payload
// before any hook runs, so a response never echoes a client's claim that a
// rule applied.
func dropClientEphemeralFields(data map[string]any) {
	for _, key := range crudEphemeralResponseKeys {
		delete(data, key)
	}
}

func stripEphemeralResponseFields(data map[string]any) map[string]any {
	if data == nil {
		return nil
	}
	out := make(map[string]any)
	for _, key := range crudEphemeralResponseKeys {
		if v, ok := data[key]; ok {
			out[key] = v
			delete(data, key)
		}
	}
	return out
}

func mergeEphemeralResponseFields(result map[string]any, ephemeral map[string]any) map[string]any {
	if len(ephemeral) == 0 {
		return result
	}
	out := result
	if out != nil {
		out = maps.Clone(out)
	} else {
		out = make(map[string]any)
	}
	for k, v := range ephemeral {
		out[k] = v
	}
	return out
}
