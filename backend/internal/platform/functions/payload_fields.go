package functions

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
)

var jsonUnmarshaler = reflect.TypeFor[json.Unmarshaler]()

// PayloadFields lists the fields each function takes. Its payload is decoded
// strictly, so a call with any other field is refused. A function that takes
// any field, or reads its payload itself, is left out.
func (r *Registry) PayloadFields() map[string][]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string][]string, len(r.payloads))
	for name, payload := range r.payloads {
		if fields, closed := jsonFields(payload); closed {
			slices.Sort(fields)
			out[name] = slices.Compact(fields)
		}
	}
	return out
}

func jsonFields(t reflect.Type) (fields []string, closed bool) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || t.Implements(jsonUnmarshaler) || reflect.PointerTo(t).Implements(jsonUnmarshaler) {
		return nil, false
	}
	fields = []string{}
	for i := range t.NumField() {
		field := t.Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if field.Anonymous && name == "" {
			embedded, ok := jsonFields(field.Type)
			if !ok {
				return nil, false
			}
			fields = append(fields, embedded...)
			continue
		}
		if !field.IsExported() || name == "-" {
			continue
		}
		if name == "" {
			name = field.Name
		}
		fields = append(fields, name)
	}
	return fields, true
}
