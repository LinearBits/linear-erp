// Package commands provides a lightweight command/handler pattern for named
// business functions (processSaleTransaction, close POS session, execute workflow).
//
// NOTE(plugincaps): migrate WireDeps and handler resolution from serviceregistry
// lookups to typed capability ports so modules wire commands without importing
// command internals.
package commands

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Command is a typed business operation with validation and audit metadata.
type Command interface {
	Name() string
	Validate(ctx context.Context) error
}

// Handler executes a command and returns a result.
type Handler[C Command, R any] interface {
	Handle(ctx context.Context, cmd C) (R, error)
}

// Middleware wraps command execution (currently: audit).
type Middleware func(next func(context.Context, Command) (any, error)) func(context.Context, Command) (any, error)

// Bus dispatches commands through middleware to handlers.
type Bus struct {
	handlers    map[string]func(context.Context, Command) (any, error)
	middlewares []Middleware
	audit       audit.Writer
}

// NewBus creates a command bus.
func NewBus(auditWriter audit.Writer) *Bus {
	return &Bus{
		handlers: make(map[string]func(context.Context, Command) (any, error)),
		middlewares: []Middleware{
			AuditMiddleware(auditWriter),
		},
		audit: auditWriter,
	}
}

// Register adds a typed handler for commands implementing Name().
func Register[C Command, R any](b *Bus, h Handler[C, R]) {
	var sample C
	name := sample.Name()
	b.handlers[name] = func(ctx context.Context, cmd Command) (any, error) {
		typed, ok := cmd.(C)
		if !ok {
			return nil, apperr.BadRequest("command type mismatch for " + name)
		}
		if err := typed.Validate(ctx); err != nil {
			return nil, err
		}
		return h.Handle(ctx, typed)
	}
}

// SetMiddleware replaces the bus middleware chain.
func (b *Bus) SetMiddleware(mw ...Middleware) {
	b.middlewares = append([]Middleware(nil), mw...)
}

// Dispatch runs a command through middleware and its handler.
func (b *Bus) Dispatch(ctx context.Context, cmd Command) (any, error) {
	handler, ok := b.handlers[cmd.Name()]
	if !ok {
		return nil, apperr.NotFoundMsg("command handler not found: " + cmd.Name())
	}
	chain := handler
	for i := len(b.middlewares) - 1; i >= 0; i-- {
		chain = b.middlewares[i](chain)
	}
	return chain(ctx, cmd)
}

// AuditMiddleware records the command execution and its outcome on the audit
// trail. The entry is written AFTER the handler runs so the recorded status
// reflects whether the command actually succeeded or was rejected (validation
// or handler error), rather than merely asserting that execution was attempted.
func AuditMiddleware(w audit.Writer) Middleware {
	return func(next func(context.Context, Command) (any, error)) func(context.Context, Command) (any, error) {
		return func(ctx context.Context, cmd Command) (any, error) {
			res, err := next(ctx, cmd)
			if w != nil {
				payload := map[string]any{
					"command": cmd.Name(),
					"status":  "success",
				}
				if err != nil {
					payload["status"] = "failed"
					payload["error"] = err.Error()
				}
				if v := logging.TenantIDFromContext(ctx); v != "" {
					payload["tenant_id"] = v
				}
				if v := logging.CompanyIDFromContext(ctx); v != "" {
					payload["company_id"] = v
				}
				if v := logging.UserIDFromContext(ctx); v != "" {
					payload["actor"] = v
				}
				w.Write(ctx, "command", cmd.Name(), "execute", payload)
			}
			return res, err
		}
	}
}
