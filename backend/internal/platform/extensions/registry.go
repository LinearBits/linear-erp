package extensions

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// hookTimeout bounds one hook: a before hook holds the write's row locks.
const hookTimeout = 5 * time.Second

// EnabledFunc reports whether a tenant has a module on.
type EnabledFunc func(ctx context.Context, tenantID, moduleID string) (bool, error)

type registered struct {
	module string
	run    func(context.Context, Write) error
}

// Registry holds every module's hooks and runs them. A nil registry has none.
type Registry struct {
	enabled EnabledFunc

	mu    sync.RWMutex
	hooks map[Declaration][]registered
}

// NewRegistry creates an empty registry. enabled decides which modules' hooks
// run for the tenant writing.
func NewRegistry(enabled EnabledFunc) *Registry {
	return &Registry{enabled: enabled, hooks: make(map[Declaration][]registered)}
}

// Register adds a module's hooks. They must match what its manifest declares,
// one for one, so the declaration can be trusted.
func (r *Registry) Register(moduleID string, declared []Declaration, hooks []Hook) error {
	if err := ValidateDeclarations(declared); err != nil {
		return fmt.Errorf("module %q %w", moduleID, err)
	}
	missing := make(map[Declaration]struct{}, len(declared))
	for _, d := range declared {
		missing[d] = struct{}{}
	}
	for _, h := range hooks {
		if h.Run == nil {
			return fmt.Errorf("module %q has an empty %s hook on %s", moduleID, h.Point, h.Entity)
		}
		if _, ok := missing[h.Declaration]; !ok {
			return fmt.Errorf("module %q has a %s hook on %s that its manifest does not declare once", moduleID, h.Point, h.Entity)
		}
		delete(missing, h.Declaration)
	}
	for d := range missing {
		return fmt.Errorf("module %q declares %s %s but has no hook for it", moduleID, d.Point, d.Entity)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	for _, h := range hooks {
		list := append(slices.Clone(r.hooks[h.Declaration]), registered{module: moduleID, run: h.Run})
		sort.SliceStable(list, func(i, j int) bool { return list[i].module < list[j].module })
		r.hooks[h.Declaration] = list
	}
	return nil
}

// Before runs the before hooks for a write and returns the first refusal. ctx
// carries the write's transaction.
func (r *Registry) Before(ctx context.Context, w Write) error {
	for _, h := range r.at(w.Entity, Before) {
		on, err := r.isOn(ctx, h.module)
		if err == nil && !on {
			continue
		}
		if err == nil {
			err = call(ctx, h.run, w)
		}
		if err == nil {
			continue
		}
		failure := &Error{Module: h.module, Entity: w.Entity, Point: Before, Operation: w.Operation, Err: err}
		logFailure(ctx, failure, w)
		if apperr.IsClientStatus(err) {
			return failure
		}
		unavailable := apperr.ServiceUnavailable(
			fmt.Sprintf("The %s module could not check this change, so nothing was saved. Try again.", h.module))
		unavailable.Err = failure
		return unavailable
	}
	return nil
}

// Has reports whether any module extends entity at point.
func (r *Registry) Has(entity string, point Point) bool {
	return len(r.at(entity, point)) > 0
}

// After runs the after hooks for a committed write. A failure is logged and
// the next module still gets its turn.
func (r *Registry) After(ctx context.Context, w Write) {
	for _, h := range r.at(w.Entity, After) {
		on, err := r.isOn(ctx, h.module)
		if err == nil && on {
			err = call(ctx, h.run, w)
		}
		if err != nil {
			logFailure(ctx, &Error{Module: h.module, Entity: w.Entity, Point: After, Operation: w.Operation, Err: err}, w)
		}
	}
}

func (r *Registry) at(entity string, point Point) []registered {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.hooks[Declaration{Entity: entitypolicy.NormalizeEntity(entity), Point: point}]
}

func (r *Registry) isOn(ctx context.Context, moduleID string) (bool, error) {
	tenantID := tenant.FromContext(ctx).TenantID
	if r.enabled == nil || tenantID == "" {
		return false, nil
	}
	return r.enabled(ctx, tenantID, moduleID)
}

func call(ctx context.Context, run func(context.Context, Write) error, w Write) (err error) {
	ctx, cancel := context.WithTimeout(ctx, hookTimeout)
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	w.Entity = entitypolicy.NormalizeEntity(w.Entity)
	w.Values = maps.Clone(w.Values)
	return run(ctx, w)
}

func logFailure(ctx context.Context, failure *Error, w Write) {
	level, kind := slog.LevelError, logging.ErrorKindInfra
	if apperr.IsClientStatus(failure.Err) {
		level, kind = slog.LevelInfo, logging.ErrorKindClient
	}
	logging.InfraEvent(ctx, level, "extensions.hook_failed",
		slog.String("extending_module", failure.Module),
		slog.String("entity", w.Entity),
		slog.String("entity_id", w.ID),
		slog.String("point", string(failure.Point)),
		slog.String("write", string(w.Operation)),
		slog.String(logging.FieldFailureLocation, "extensions.Registry"),
		slog.String(logging.FieldErrorKind, string(kind)),
		logging.ErrorAttr(failure.Err),
	)
}
