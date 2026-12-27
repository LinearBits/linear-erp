package functions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// SuccessIndicator is an optional interface that function response types can
// implement to indicate whether the operation was semantically successful.
// When a function returns a type implementing this and IsSuccess() returns false,
// the HTTP handler will return a 400 Bad Request instead of 200 OK.
type SuccessIndicator interface {
	IsSuccess() bool
}

// Executor is the interface every named function must implement.
type Executor interface {
	Execute(ctx context.Context, payload json.RawMessage) (any, error)
}

// ExecutorFunc adapts a plain function to the Executor interface.
type ExecutorFunc func(ctx context.Context, payload json.RawMessage) (any, error)

func (f ExecutorFunc) Execute(ctx context.Context, payload json.RawMessage) (any, error) {
	return f(ctx, payload)
}

// ErrFunctionNotFound is the sentinel returned (wrapped) by Dispatch when the
// requested function name is not registered. It is built on apperr.NotFoundMsg
// so that apperr.HTTPStatus yields 404 and callers can match it via errors.Is.
var ErrFunctionNotFound = apperr.NotFoundMsg("function not found")

// Registry is a concurrency-safe registry of named function executors.
// Modules register their functions at startup; the HTTP handler dispatches
// through the registry at runtime.
type Registry struct {
	mu          sync.RWMutex
	handlers    map[string]Executor
	permissions map[string]Permission
	// collisions accumulates names that were registered more than once. The
	// second (and later) registration is dropped — keeping the FIRST handler —
	// so this list lets startup fail-fast via AssertNoFunctionRPCCollisions
	// rather than silently shadowing a handler.
	collisions []string
	// lifecycles describes each lifecycle function: the entity whose status
	// it moves and the payload it takes (see RegisterMapLifecycle and
	// WithLifecycle).
	lifecycles map[string]LifecycleFunction
	// readOnly holds the functions registered WithReadOnly.
	readOnly map[string]struct{}
	// branches holds how each function treats a caller held to some branches,
	// for those that said (WithBranchChoice, WithWholeCompany).
	branches map[string]BranchRule
	// records holds the record a call is about, for the functions that said
	// (WithRecord, WithoutRecord).
	records map[string]RecordKey
	// payloads holds the type each function decodes its payload into
	// (RegisterTyped).
	payloads map[string]reflect.Type
	guard    CallGuard
}

// Permission defines the authorization required to execute a function.
type Permission struct {
	Resource string // e.g., "sale", "employee"
	Action   string // e.g., "create", "view", "edit"
	AllowAll bool   // if true, bypasses authorization (for public/health endpoints)
}

// RegistryOption configures a function registration.
type RegistryOption func(*registrationConfig)

type registrationConfig struct {
	permission Permission
	readOnly   bool
	branches   BranchRule
	record     RecordKey
	lifecycle  *Lifecycle
	payload    reflect.Type
}

// WithPermission requires a specific resource and action to execute the function.
// Action accepts platformauth.Action or plugincaps.Action* string constants.
func WithPermission[A ~string](resource string, action A) RegistryOption {
	return func(c *registrationConfig) {
		c.permission = Permission{Resource: resource, Action: string(action)}
	}
}

// WithAllowAll allows the function to be executed without any specific permissions.
func WithAllowAll() RegistryOption {
	return func(c *registrationConfig) {
		c.permission = Permission{AllowAll: true}
	}
}

// WithReadOnly declares that the function has no side effects: no DB writes,
// no status changes, no messages. Clients skip the Idempotency-Key for it and
// the idempotency middleware never stores its responses.
func WithReadOnly() RegistryOption {
	return func(c *registrationConfig) {
		c.readOnly = true
	}
}

// NewRegistry creates an empty function registry.
func NewRegistry() *Registry {
	return &Registry{
		handlers:    make(map[string]Executor),
		permissions: make(map[string]Permission),
		readOnly:    make(map[string]struct{}),
		branches:    make(map[string]BranchRule),
		records:     make(map[string]RecordKey),
		payloads:    make(map[string]reflect.Type),
	}
}

// MustRegistry type-checks an untyped function registry hook argument and
// panics with a clearer owner-scoped wiring error when it is not a *Registry.
func MustRegistry(registry any, owner string) *Registry {
	reg, ok := registry.(*Registry)
	if !ok || reg == nil {
		panic(fmt.Errorf("%s: expected *functions.Registry, got %T", owner, registry))
	}
	return reg
}

// AsRegistry type-checks an untyped function registry hook argument and
// returns the typed registry when available.
func AsRegistry(registry any) (*Registry, bool) {
	reg, ok := registry.(*Registry)
	return reg, ok && reg != nil
}

// ApplyRegistry invokes visit when registry is a *Registry and reports whether
// the cast succeeded.
func ApplyRegistry(registry any, visit func(*Registry)) bool {
	reg, ok := AsRegistry(registry)
	if !ok {
		return false
	}
	visit(reg)
	return true
}

// WithRegistry adapts a typed registry callback to an untyped module hook.
// Non-registry inputs are ignored so optional/best-effort hooks can no-op cleanly.
func WithRegistry(visit func(*Registry)) func(any) {
	return func(registry any) {
		ApplyRegistry(registry, visit)
	}
}

// Register adds a named function executor to the registry.
// If the name is already registered, the call is a no-op and the collision is
// recorded (and logged) so that AssertNoFunctionRPCCollisions can fail startup.
// Register itself never panics, so an accidental double-registration (e.g.
// hot-reload or test setups) does not crash a running server; instead the
// dropped handler is surfaced as a boot-time error.
func (r *Registry) Register(name string, executor Executor, opts ...RegistryOption) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.handlers[name]; exists {
		// Bug 17: do not panic. The second handler is dropped (the FIRST one is
		// kept), so its function would otherwise become an unregistered 400 with
		// only a buried log as signal. Record it so startup can fail-fast.
		r.collisions = append(r.collisions, name)
		logging.InfraEvent(
			logging.RootContext("platform", "functions"),
			slog.LevelWarn, "function.registry.duplicate_registration_dropped",
			slog.String("module", "functions"),
			slog.String("operation", "register"),
			slog.String("failure_location", "functions.registry.register"),
			slog.String("function", name),
		)
		return
	}

	cfg := &registrationConfig{}
	for _, opt := range opts {
		opt(cfg)
	}

	r.handlers[name] = executor
	r.permissions[name] = cfg.permission
	if cfg.readOnly {
		r.readOnly[name] = struct{}{}
	}
	if cfg.branches != BranchRuleNone {
		r.branches[name] = cfg.branches
	}
	if cfg.record != (RecordKey{}) {
		r.records[name] = cfg.record
	}
	if cfg.payload != nil {
		r.payloads[name] = cfg.payload
	}
	if cfg.lifecycle != nil {
		r.recordLifecycleLocked(name, *cfg.lifecycle)
	}
}

// RegisterFunc is a convenience wrapper that registers an ExecutorFunc.
func (r *Registry) RegisterFunc(
	name string,
	fn func(ctx context.Context, payload json.RawMessage) (any, error),
	opts ...RegistryOption,
) {
	r.Register(name, ExecutorFunc(fn), opts...)
}

// RegisterTyped registers a function that decodes payload into T using strict JSON rules.
func RegisterTyped[T any, R any](
	r *Registry,
	name string,
	fn func(ctx context.Context, req T) (R, error),
	opts ...RegistryOption,
) {
	r.RegisterFunc(name, func(ctx context.Context, payload json.RawMessage) (any, error) {
		var req T
		dec := json.NewDecoder(bytes.NewReader(payload))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			return nil, apperr.BadRequest("invalid payload: " + err.Error())
		}

		return fn(ctx, req)
	}, append(opts, func(c *registrationConfig) { c.payload = reflect.TypeFor[T]() })...)
}

// RegisterMapFunc registers a function that decodes payload into a map payload.
func RegisterMapFunc(
	r *Registry,
	name string,
	fn func(ctx context.Context, payload map[string]any) (any, error),
	opts ...RegistryOption,
) {
	RegisterTyped(r, name, func(ctx context.Context, req map[string]any) (any, error) {
		if req == nil {
			req = map[string]any{}
		}
		return fn(ctx, req)
	}, opts...)
}

// Dispatch looks up the named function and executes it. Returns an error
// wrapping ErrFunctionNotFound (errors.Is-matchable, maps to HTTP 404) if the
// name is not registered.
func (r *Registry) Dispatch(ctx context.Context, name string, payload json.RawMessage) (any, error) {
	start := time.Now()
	if logging.ModuleFromContext(ctx) == "" {
		ctx = logging.WithModule(ctx, "functions")
	}
	ctx = logging.WithOperationName(ctx, "dispatch")
	r.mu.RLock()
	executor, ok := r.handlers[name]
	call := r.callLocked(name)
	permission := call.Permission
	guard := r.guard
	_, readOnly := r.readOnly[name]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("function %q not found: %w", name, ErrFunctionNotFound)
	}
	logging.InfraEvent(
		ctx, slog.LevelDebug, "function.dispatch.started",
		slog.String("function", name),
	)

	ctx = plugincaps.WithGate(ctx, plugincaps.Gate{Resource: permission.Resource, Action: permission.Action})
	ctx = plugincaps.WithCallRegister(ctx, sync.OnceValue(func() string { return registerNamed(payload) }))
	if readOnly {
		ctx = runner.OnlyAsking(ctx)
	}
	var result any
	var err error
	if guard != nil {
		call.Payload = payload
		payload, err = guard(ctx, call)
	}
	if err == nil {
		result, err = executor.Execute(ctx, payload)
	}
	elapsed := time.Since(start)
	observability.RecordFunctionDispatchDuration(name, elapsed)
	if err != nil {
		level := slog.LevelError
		eventName := "function.dispatch.failed"
		if errors.Is(err, context.Canceled) || apperr.ClientMessage(err) == "request_canceled" {
			// Client-aborted requests are expected under rapid navigation/filter churn.
			// Keep signal, but down-level to avoid infra warning noise.
			level = slog.LevelInfo
			eventName = "function.dispatch.canceled"
		} else if status := apperr.HTTPStatus(err); status >= 400 && status < 500 {
			level = slog.LevelWarn
		}
		logging.InfraEvent(
			ctx, level, eventName,
			slog.String("function", name),
			slog.String("elapsed", elapsed.String()),
			logging.ErrorAttr(err),
		)
		return nil, err
	}
	logging.InfraEvent(
		ctx, slog.LevelDebug, "function.dispatch.completed",
		slog.String("function", name),
		slog.String("elapsed", elapsed.String()),
	)
	return result, nil
}

// Has returns true if a function with the given name is registered.
func (r *Registry) Has(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.handlers[name]
	return ok
}

// GetPermission returns the registered permission for a function.
func (r *Registry) GetPermission(name string) (Permission, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.permissions[name]
	return p, ok
}

// Names returns all registered function names (for debugging/docs).
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.handlers))
	for name := range r.handlers {
		names = append(names, name)
	}
	return names
}

// ListLifecycles returns every registered lifecycle function descriptor sorted
// by entity name and function name. Callers receive copies so mutations never
// affect the registry.
func (r *Registry) ListLifecycles() []LifecycleFunction {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]LifecycleFunction, 0, len(r.lifecycles))
	for _, lc := range r.lifecycles {
		cp := lc
		if len(lc.Actions) > 0 {
			cp.Actions = make([]string, len(lc.Actions))
			copy(cp.Actions, lc.Actions)
		}
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Entity != out[j].Entity {
			return out[i].Entity < out[j].Entity
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// IsReadOnly reports whether the named function was registered WithReadOnly.
func (r *Registry) IsReadOnly(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.readOnly[name]
	return ok
}

// ReadOnlyNames returns the sorted names of all functions registered WithReadOnly.
func (r *Registry) ReadOnlyNames() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.readOnly))
	for name := range r.readOnly {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Collisions returns the names that were registered more than once. Each
// duplicate registration after the first is recorded here; the first handler is
// the one that remains active.
func (r *Registry) Collisions() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, len(r.collisions))
	copy(out, r.collisions)
	return out
}

// AssertNoFunctionRPCCollisions returns an error if any function name was
// registered more than once. Intended to be called once at startup (fail-fast),
// analogous to AssertFunctionRPCPolicies, so a silently-dropped second handler
// (which would otherwise surface only as a buried log and a 400 "not
// registered" at call time) aborts boot instead.
func AssertNoFunctionRPCCollisions(reg *Registry) error {
	collisions := reg.Collisions()
	if len(collisions) == 0 {
		return nil
	}
	sort.Strings(collisions)
	return fmt.Errorf(
		"function RPC name collision for %d function(s): %s "+
			"(each function name must be registered exactly once)",
		len(collisions), strings.Join(collisions, ", "),
	)
}
