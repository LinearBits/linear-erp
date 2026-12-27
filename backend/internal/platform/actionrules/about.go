package actionrules

import (
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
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
	return entityOf(call), true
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
	payload, closed := registry.Payload(name)
	return aboutOf(call, entity, payload, closed), true
}

// aboutOf describes a call. closed says that payload is everything it takes.
func aboutOf(call functions.Call, entity string, payload []functions.PayloadField, closed bool) rulehooks.About {
	about := rulehooks.About{Entity: entity, Loose: !closed, ID: recordKey(call, payload, closed)}
	// A function that reads its payload itself still says how it finds the
	// record and which words it takes.
	if !closed {
		payload = said(call)
	}
	for _, field := range payload {
		if !entitypolicy.IsSecretInput(field.Name) {
			about.Request = append(about.Request, requestField(field, call, about.ID))
		}
	}
	return about
}

// said are the fields a function that reads its payload itself says it takes.
func said(call functions.Call) []functions.PayloadField {
	names := []string{call.About.IDKey}
	if call.Record != nil {
		names = []string{call.Record.IDKey, call.Record.ActionKey, call.Record.ReasonKey}
	}
	var out []functions.PayloadField
	for _, name := range names {
		if name != "" {
			out = append(out, functions.PayloadField{Name: name, Type: reflect.TypeFor[string]()})
		}
	}
	return out
}

func requestField(field functions.PayloadField, call functions.Call, key string) recordfields.Field {
	out := recordfields.Field{Name: field.Name, Label: recordfields.Label(field.Name), Kind: kind(field.Type)}
	if call.Record != nil && field.Name == call.Record.ActionKey {
		out.Options = slices.Clone(call.Record.Actions)
	}
	if out.Kind != recordfields.Text {
		return out
	}
	record := recordfields.ConnectedRecord(field.Name)
	if field.Name == key {
		record = entityOf(call)
	}
	if record != "" {
		out.Kind, out.Record = recordfields.Record, record
		if connection := out.Connection(); connection != "" && connection != out.Name {
			out.Label = recordfields.Label(connection)
		}
	}
	return out
}

// entityOf is the type of the record a call is about: the one the function
// names, or the kind its permission is for.
func entityOf(call functions.Call) string {
	if call.Record != nil {
		return call.Record.Entity
	}
	if call.About.None {
		return ""
	}
	if call.About.Entity != "" {
		return call.About.Entity
	}
	if def, ok := entityregistry.Get(call.Permission.Resource); ok && !def.Internal {
		return recordfields.Spelled(def.Name)
	}
	return ""
}

// recordKey is the field of a request that carries the id of the record the
// call is about, "" for a request that names none: one that makes a new
// record, or works on a whole list. A function that does not say what it takes
// is asked by "id" alone: which other field it reads is not known, and a
// caller could add one to have the rule look at another record.
func recordKey(call functions.Call, payload []functions.PayloadField, closed bool) string {
	if call.Record != nil {
		return call.Record.IDKey
	}
	if call.About.IDKey != "" || call.About.None {
		return call.About.IDKey
	}
	if !closed || slices.ContainsFunc(payload, func(field functions.PayloadField) bool { return field.Name == "id" }) {
		return "id"
	}
	entity := entitypolicy.NormalizeEntity(entityOf(call))
	if entity == "" {
		return ""
	}
	key, nearest := "", 0
	for _, field := range payload {
		if near := namesRecord(field.Name, entity); near > nearest {
			key, nearest = field.Name, near
		}
	}
	return key
}

// namesRecord says how closely an id field is called after a record type:
// purchase_order_id is the purchase order itself, bill_id another name of an
// invoice, segment_id the short name of a customer segment. It is 0 for a
// field that names something else.
func namesRecord(field, entity string) int {
	stem, ok := strings.CutSuffix(field, "_id")
	if !ok {
		return 0
	}
	named := entitypolicy.NormalizeEntity(stem)
	other := entitypolicy.NormalizeEntity(recordfields.ConnectedRecord(field))
	switch {
	case named == "":
		return 0
	case named == entity:
		return 3
	case other == entity && !strings.Contains(stem, "_"):
		return 2
	case other == "" && (strings.HasSuffix(entity, named) || strings.HasPrefix(entity, named)):
		return 1
	}
	return 0
}

var (
	timeType    = reflect.TypeFor[time.Time]()
	decimalType = reflect.TypeFor[interface{ InexactFloat64() float64 }]()
)

func kind(t reflect.Type) recordfields.Kind {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch {
	case t == timeType:
		return recordfields.DateTime
	case t.Implements(decimalType):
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
