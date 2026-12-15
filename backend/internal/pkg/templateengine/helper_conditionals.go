package templateengine

import (
	"fmt"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"

	"github.com/aymerick/raymond"
)

func registerConditionalHelpers() {
	registerHelper("ifGt", ifGt)
	registerHelper("ifLt", ifLt)
	registerHelper("ifEq", ifEq)
	registerHelper("ifGte", ifGte)
}

func ifGt(a, b any, options *raymond.Options) string {
	if conv.ToFloat64(a) > conv.ToFloat64(b) {
		return options.Fn()
	}
	return options.Inverse()
}

func ifLt(a, b any, options *raymond.Options) string {
	if conv.ToFloat64(a) < conv.ToFloat64(b) {
		return options.Fn()
	}
	return options.Inverse()
}

func ifEq(a, b any, options *raymond.Options) string {
	if fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b) {
		return options.Fn()
	}
	return options.Inverse()
}

func ifGte(a, b any, options *raymond.Options) string {
	if conv.ToFloat64(a) >= conv.ToFloat64(b) {
		return options.Fn()
	}
	return options.Inverse()
}
