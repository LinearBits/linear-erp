package http

import "net/http"

// Middleware is a request wrapper used by staged pipeline composition.
type Middleware func(http.Handler) http.Handler

// MiddlewareStage groups middleware under a stable stage name so the app
// composition root can assemble request pipelines declaratively.
type MiddlewareStage struct {
	Name       string
	Middleware []Middleware
}

// Stage creates a named middleware stage.
func Stage(name string, middleware ...Middleware) MiddlewareStage {
	return MiddlewareStage{
		Name:       name,
		Middleware: middleware,
	}
}

// FlattenStages returns the middleware for each stage in order, skipping nil entries.
func FlattenStages(stages ...MiddlewareStage) []func(http.Handler) http.Handler {
	var out []func(http.Handler) http.Handler
	for _, stage := range stages {
		for _, mw := range stage.Middleware {
			if mw != nil {
				out = append(out, mw)
			}
		}
	}
	return out
}
