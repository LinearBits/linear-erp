package logicinvoke

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// EvaluateExtended runs any extended-catalog logic key with JSON-first fallback.
func EvaluateExtended(ctx context.Context, logicKey string, input map[string]any) (map[string]any, bool) {
	r, ok := ResolveOptional(ctx, logicKey, input)
	if !ok || r.Error != "" || len(r.Output) == 0 {
		return nil, false
	}
	return r.Output, true
}

// FloatOutput reads a float field from extended logic output, coercing JSON numbers.
func FloatOutput(out map[string]any, keys ...string) (float64, bool) {
	for _, key := range keys {
		if v, ok := out[key]; ok && v != nil {
			return conv.ToFloat64(v), true
		}
	}
	return 0, false
}

// StringOutput reads a string field from extended logic output.
func StringOutput(out map[string]any, keys ...string) (string, bool) {
	for _, key := range keys {
		if v, ok := out[key].(string); ok && v != "" {
			return v, true
		}
	}
	return "", false
}

// BoolOutput reads a bool field from extended logic output, coercing common JSON shapes.
func BoolOutput(out map[string]any, keys ...string) (bool, bool) {
	for _, key := range keys {
		if v, ok := out[key]; ok && v != nil {
			return logicBoolCoerce(v), true
		}
	}
	return false, false
}

func logicBoolCoerce(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return strings.EqualFold(strings.Trim(x, `"`), "true")
	default:
		return strings.EqualFold(conv.AsString(x), "true")
	}
}
