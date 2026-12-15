package crud

import (
	"context"
	"reflect"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

// Validator defines an interface for validating entity data during CRUD operations.
type Validator interface {
	Validate(ctx context.Context, data map[string]any) error
}

// RequireFields returns validators that enforce non-empty values for the given fields.
func RequireFields(fields ...string) []Validator {
	if len(fields) == 0 {
		return nil
	}
	return []Validator{RequiredFieldsValidator{Fields: fields}}
}

// RequiredFieldsValidator ensures that specific fields are present and not empty.
type RequiredFieldsValidator struct {
	Fields []string
}

// Validate checks all required fields.
func (v RequiredFieldsValidator) Validate(ctx context.Context, data map[string]any) error {
	var ve validation.Errors
	for _, field := range v.Fields {
		if !hasRequiredValue(data[field]) {
			ve.Add(validation.Required(field, ""))
		}
	}
	return ve.ToError()
}

func hasRequiredValue(value any) bool {
	if value == nil {
		return false
	}
	if text, ok := value.(string); ok {
		return strings.TrimSpace(text) != ""
	}
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return !rv.IsNil()
	default:
		return true
	}
}

// TagValidator validates map data against standard validation tags.
type TagValidator struct {
	Tags map[string]string
}

// Validate checks the map against the tags.
func (v TagValidator) Validate(ctx context.Context, data map[string]any) error {
	return validation.Map(data, v.Tags)
}

// CustomValidator wraps a custom validation function.
type CustomValidator struct {
	Fn func(ctx context.Context, data map[string]any) error
}

// Validate executes the custom function.
func (v CustomValidator) Validate(ctx context.Context, data map[string]any) error {
	if v.Fn != nil {
		return v.Fn(ctx, data)
	}
	return nil
}
