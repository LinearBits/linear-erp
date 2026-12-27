// Package runner is the neutral cross-module entry point for Logic Engine execution.
// The workflow module registers the concrete executor at startup; sales, finance, and
// other modules call Execute without importing the workflow package.
package runner

import (
	"context"
	"errors"
	"sync"

	"go.opentelemetry.io/otel/attribute"

	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// ErrNotRegistered is returned when no executor has been wired at startup.
var ErrNotRegistered = errors.New("logicrunner: not registered")

// Result is the outcome of a logic key evaluation.
type Result struct {
	Output       map[string]any
	Trace        map[string]any
	FallbackUsed bool
	Error        string
}

// Executor runs logic keys against tenant decision tables / graphs.
type Executor interface {
	Execute(ctx context.Context, logicKey string, input map[string]any, tableID string) (*Result, error)
	HasTables(ctx context.Context, logicKey string) (bool, error)
	IsPublished(ctx context.Context, logicKey string) (bool, error)
}

// executorAs is the wired executor as a T, the interface one question needs.
func executorAs[T any]() (T, bool) {
	defaultRegistry.mu.RLock()
	defer defaultRegistry.mu.RUnlock()
	reader, ok := defaultRegistry.exec.(T)
	return reader, ok
}

// Own reports whether the rule that runs under logicKey was written in this
// company or workspace: false while the platform's example runs, and while the
// rule is turned off. Ask it before gathering facts that only such a rule needs.
func Own(ctx context.Context, logicKey string) (bool, error) {
	reader, ok := executorAs[interface {
		Own(ctx context.Context, logicKey string) (bool, error)
	}]()
	if !ok {
		return false, nil
	}
	return reader.Own(ctx, logicKey)
}

// OwnTexts lists the texts a rule written in this company or workspace compares
// with and answers. It is empty while the platform's example runs.
func OwnTexts(ctx context.Context, logicKey string) ([]string, error) {
	reader, ok := executorAs[interface {
		OwnTexts(ctx context.Context, logicKey string) ([]string, error)
	}]()
	if !ok {
		return nil, nil
	}
	return reader.OwnTexts(ctx, logicKey)
}

// Title is the name people know the rule under logicKey by, or the key itself.
func Title(logicKey string) string {
	if reader, ok := executorAs[interface{ Title(logicKey string) string }](); ok {
		if title := reader.Title(logicKey); title != "" {
			return title
		}
	}
	return logicKey
}

// Registry stores the currently wired logic executor.
type Registry struct {
	mu   sync.RWMutex
	exec Executor
}

func newRegistry() *Registry {
	return &Registry{}
}

var defaultRegistry = newRegistry()

// Register sets the global logic executor (typically from the workflow module).
func Register(e Executor) {
	defaultRegistry.Register(e)
}

// Register sets the registry's logic executor.
func (r *Registry) Register(e Executor) {
	r.mu.Lock()
	r.exec = e
	r.mu.Unlock()
}

// Available reports whether an executor has been registered.
func Available() bool {
	return defaultRegistry.Available()
}

// Available reports whether an executor has been registered.
func (r *Registry) Available() bool {
	r.mu.RLock()
	ok := r.exec != nil
	r.mu.RUnlock()
	return ok
}

// Execute runs a logic key. On error or empty output callers apply their built-in default policy.
func Execute(ctx context.Context, logicKey string, input map[string]any, tableID string) (*Result, error) {
	return defaultRegistry.Execute(ctx, logicKey, input, tableID)
}

// Execute runs a logic key. On error or empty output callers apply their built-in default policy.
func (r *Registry) Execute(ctx context.Context, logicKey string, input map[string]any, tableID string) (*Result, error) {
	ctx, span := observability.StartSpan(ctx, "logicengine.execute")
	defer span.End()
	span.SetAttributes(
		attribute.String("logicengine.key", logicKey),
		attribute.String("logicengine.table_id", tableID),
	)

	r.mu.RLock()
	e := r.exec
	r.mu.RUnlock()
	if e == nil {
		return nil, ErrNotRegistered
	}
	result, err := e.Execute(ctx, logicKey, input, tableID)
	if err != nil {
		span.RecordError(err)
	}
	return result, err
}
