package service

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
)

// flat gives each of the company's own fields in values a name of its own
// ("custom_fields.delivery_area"), so a line is compared and undone field by
// field.
func flat(values map[string]any) map[string]any {
	out := make(map[string]any, len(values))
	for field, value := range values {
		own, ok := value.(map[string]any)
		if field != customfields.Column || !ok {
			out[field] = value
			continue
		}
		for key, v := range own {
			out[customfields.Prefix+key] = v
		}
	}
	return out
}

// nested puts what flat took apart back in the one column that stores it.
func nested(values map[string]any) map[string]any {
	out := make(map[string]any, len(values))
	own := map[string]any{}
	for field, value := range values {
		if key, ok := strings.CutPrefix(field, customfields.Prefix); ok {
			own[key] = value
			continue
		}
		out[field] = value
	}
	if len(own) > 0 {
		out[customfields.Column] = own
	}
	return out
}

func isOwnField(field string) bool { return strings.HasPrefix(field, customfields.Prefix) }
