package functions

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
)

var jsonUnmarshaler = reflect.TypeFor[json.Unmarshaler]()

// PayloadField is one field of a function's payload.
type PayloadField struct {
	Name string
	Type reflect.Type
}

// PayloadFields lists the fields each function takes. Its payload is decoded
// strictly, so a call with any other field is refused. A function that takes
// any field, or reads its payload itself, is left out.
func (r *Registry) PayloadFields() map[string][]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string][]string, len(r.payloads))
	for name, payload := range r.payloads {
		if fields, closed := jsonFields(payload); closed {
			names := make([]string, len(fields))
			for i, field := range fields {
				names[i] = field.Name
			}
			slices.Sort(names)
			out[name] = slices.Compact(names)
		}
	}
	return out
}

// Payload lists the fields of one function in the order it declares them,
// false for a function PayloadFields leaves out.
func (r *Registry) Payload(name string) ([]PayloadField, bool) {
	r.mu.RLock()
	payload, typed := r.payloads[name]
	r.mu.RUnlock()
	if !typed {
		return nil, false
	}
	return jsonFields(payload)
}

func jsonFields(t reflect.Type) (fields []PayloadField, closed bool) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || t.Implements(jsonUnmarshaler) || reflect.PointerTo(t).Implements(jsonUnmarshaler) {
		return nil, false
	}
	fields = []PayloadField{}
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
		fields = append(fields, PayloadField{Name: name, Type: field.Type})
	}
	return fields, true
}
