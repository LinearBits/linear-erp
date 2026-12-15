package http

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"

	chimw "github.com/go-chi/chi/v5/middleware"
)

// TimeoutMiddleware bounds a request with a context deadline. Handlers must
// honour their context (the DB driver and outbound clients do); nothing can
// stop one that does not. When the deadline passes before the handler wrote
// anything, the client gets a 504 error envelope; a response the handler
// already started (its own 504, or a streamed body) is left alone.
func TimeoutMiddleware(d time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			r = r.WithContext(ctx)
			ww := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			if errors.Is(ctx.Err(), context.DeadlineExceeded) && ww.Status() == 0 && ww.BytesWritten() == 0 {
				RespondError(w, r, context.DeadlineExceeded)
			}
		})
	}
}

// Per-route handler budgets, nested inside the outer request timeout that
// CommonMiddleware applies to every request (MiddlewareConfig.RequestTimeout).
// Defaults match config_raw.go and are overridden at startup via ConfigureTimeouts.
var (
	CRUDTimeout     = TimeoutMiddleware(30 * time.Second)
	ExportTimeout   = TimeoutMiddleware(120 * time.Second)
	FunctionTimeout = TimeoutMiddleware(60 * time.Second)
	AITimeout       = TimeoutMiddleware(120 * time.Second)
)

// aiFunctionNames lists /functions/{fn} handlers that use the longer AI timeout budget.
// None today: no registered function calls a language model. The endpoints that
// do (/ai/chat, /integrations/core/InvokeLLM and GenerateImage) are routes and
// take the budget through AIRouteTimeout.
var aiFunctionNames = map[string]struct{}{}

// AIRouteTimeout bounds a route that waits on a language-model provider with the
// AI budget (AI_TIMEOUT_SECONDS). The budget is read per request, so a value set
// by ConfigureTimeouts after the route was mounted still applies.
func AIRouteTimeout(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		AITimeout(next).ServeHTTP(w, r)
	})
}

// AIFunctionNames returns the sorted functions that run under the AI timeout budget.
func AIFunctionNames() []string { return sortedFunctionNames(aiFunctionNames) }

func sortedFunctionNames(names map[string]struct{}) []string {
	out := make([]string, 0, len(names))
	for name := range names {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// FunctionRouteTimeout applies FunctionTimeout or AITimeout based on the
// invoked function name in /functions/{fn}. Mount it after routing (chi With):
// in a Use middleware {fn} is not resolved yet and every call gets FunctionTimeout.
func FunctionRouteTimeout(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fn := chi.URLParam(r, "fn")
		var handler http.Handler
		switch {
		case isNamedFunction(fn, aiFunctionNames):
			handler = AITimeout(next)
		default:
			handler = FunctionTimeout(next)
		}
		handler.ServeHTTP(w, r)
	})
}

func isNamedFunction(fn string, names map[string]struct{}) bool {
	if fn == "" {
		return false
	}
	_, ok := names[fn]
	return ok
}

// ConfigureTimeouts overrides the per-route timeout middleware using config values (in seconds).
// Zero or negative values keep the existing defaults.
func ConfigureTimeouts(crudSec, exportSec, functionSec, aiSec int) {
	if crudSec > 0 {
		CRUDTimeout = TimeoutMiddleware(time.Duration(crudSec) * time.Second)
	}
	if exportSec > 0 {
		ExportTimeout = TimeoutMiddleware(time.Duration(exportSec) * time.Second)
	}
	if functionSec > 0 {
		FunctionTimeout = TimeoutMiddleware(time.Duration(functionSec) * time.Second)
	}
	if aiSec > 0 {
		AITimeout = TimeoutMiddleware(time.Duration(aiSec) * time.Second)
	}
}
