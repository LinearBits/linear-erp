package pluginkit

import (
	"fmt"

	"github.com/go-chi/chi/v5"
)

// MustChiRouter type-checks an untyped route hook argument and panics with a
// clearer module-scoped wiring error when it is not a chi.Router.
func MustChiRouter(router any, moduleName string) chi.Router {
	r, ok := router.(chi.Router)
	if !ok || r == nil {
		panic(fmt.Errorf("%s: expected chi.Router, got %T", moduleName, router))
	}
	return r
}

// AsChiRouter type-checks an untyped route hook argument and returns the typed
// chi.Router when available.
func AsChiRouter(router any) (chi.Router, bool) {
	r, ok := router.(chi.Router)
	return r, ok && r != nil
}

// ApplyChiRouter invokes visit when router is a chi.Router and reports whether
// the cast succeeded.
func ApplyChiRouter(router any, visit func(chi.Router)) bool {
	r, ok := AsChiRouter(router)
	if !ok {
		return false
	}
	visit(r)
	return true
}

// WithChiRouter adapts a typed chi.Router callback to an untyped module hook.
// Non-chi inputs are ignored so optional/best-effort hooks can no-op cleanly.
func WithChiRouter(visit func(chi.Router)) func(any) {
	return func(router any) {
		ApplyChiRouter(router, visit)
	}
}
