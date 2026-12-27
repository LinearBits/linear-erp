package actionrules

import (
	"reflect"
	"slices"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// Entity is the type of the record a function is about, "" for none. It is
// false for a function no rule stands before (see About).
func Entity(registry Functions, name string) (string, bool) {
	call, ok := registry.Describe(name)
	if !ok || registry.IsReadOnly(name) || !rulehooks.OpenAction(name) {
		return "", false
	}
	entity, _ := kindOf(call)
	return entity, true
}

// About describes a function to the guide of the rule before it. It is false
// for a function no rule stands before: one that only reads, one that is
// closed to rules, one that does not exist.
func About(registry Functions, name string) (rulehooks.About, bool) {
	entity, ok := Entity(registry, name)
	if !ok {
		return rulehooks.About{}, false
	}
	call, _ := registry.Describe(name)
	about := rulehooks.About{Entity: entity}
	_, about.ID = kindOf(call)
	payload, closed := registry.Payload(name)
	about.Loose = !closed
	for _, field := range payload {
		about.Request = append(about.Request, requestField(field, call))
	}
	// A function that reads its payload itself still says how it finds the
	// record and which words it takes.
	if call.Record != nil && !closed {
		for _, key := range []string{call.Record.IDKey, call.Record.ActionKey, call.Record.ReasonKey} {
			if key != "" {
				about.Request = append(about.Request, requestField(functions.PayloadField{Name: key, Type: reflect.TypeFor[string]()}, call))
			}
		}
	}
	return about, true
}

func requestField(field functions.PayloadField, call functions.Call) recordfields.Field {
	out := recordfields.Field{Name: field.Name, Label: recordfields.Label(field.Name), Kind: kind(field.Type)}
	if call.Record != nil && field.Name == call.Record.ActionKey {
		out.Options = slices.Clone(call.Record.Actions)
	}
	if out.Kind != recordfields.Text {
		return out
	}
	record := recordfields.ConnectedRecord(field.Name)
	if entity, id := kindOf(call); field.Name == id {
		record = entity
	}
	if record != "" {
		out.Kind, out.Record = recordfields.Record, record
		if connection := out.Connection(); connection != "" && connection != out.Name {
			out.Label = recordfields.Label(connection)
		}
	}
	return out
}

var (
	timeType = reflect.TypeFor[time.Time]()
	decimal  = reflect.TypeFor[interface{ InexactFloat64() float64 }]()
)

func kind(t reflect.Type) recordfields.Kind {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch {
	case t == timeType:
		return recordfields.DateTime
	case t.Implements(decimal):
		return recordfields.Number
	}
	switch t.Kind() {
	case reflect.String:
		return recordfields.Text
	case reflect.Bool:
		return recordfields.YesNo
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return recordfields.Number
	}
	return recordfields.Data
}
