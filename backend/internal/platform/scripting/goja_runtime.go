package scripting

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dop251/goja"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	DefaultTimeoutMs = 500
	MaxScriptBytes   = 64 * 1024

	// MaxMemoryBytes is the canonical per-execution heap-growth ceiling (alias for
	// DefaultMemoryLimitBytes). See DefaultMemoryLimitBytes for enforcement details.
	MaxMemoryBytes = DefaultMemoryLimitBytes

	// MaxSandboxTimeout is the default advisory execution deadline for tenant scripts.
	MaxSandboxTimeout = DefaultTimeoutMs * time.Millisecond

	// MaxCallStackSize bounds the maximum JavaScript function-call depth. goja's
	// default is math.MaxInt32, which lets an unbounded/infinite recursion grow
	// the call stack until the process exhausts memory. Capping the depth makes
	// runaway recursion throw a *goja.StackOverflowError (returned by RunString)
	// long before it can consume meaningful heap. 2000 is generous for legitimate
	// tenant scripts while still tripping well short of memory pressure.
	MaxCallStackSize = 2000

	// DefaultMemoryLimitBytes is the default per-execution heap-growth ceiling.
	// goja exposes no native heap cap (no SetMemoryLimit/MemUsage API in this
	// version), so the watchdog goroutine below polls process HeapAlloc and
	// aborts the VM once HeapAlloc grows by more than this many bytes beyond the
	// baseline captured at the start of execution. 128 MiB is generous for
	// legitimate tenant scripts (which transform small JSON payloads) while still
	// stopping an allocation bomb (e.g. `while(true){a.push(new Array(1e6))}`)
	// well before it can OOM the process within the timeout window.
	DefaultMemoryLimitBytes = 128 * 1024 * 1024

	// memoryPollInterval is how often the watchdog samples process heap usage
	// via lock-free runtime/metrics reads to catch runaway allocation loops
	// without triggering Stop-The-World runtime.ReadMemStats pauses.
	memoryPollInterval = 25 * time.Millisecond

	// maxConcurrentScripts bounds the TOTAL number of goja executions running at
	// once across the whole process. Without it, the per-script watchdog scales its
	// ceiling by concurrency (N*memLimit), so unbounded concurrent scripts could
	// each allocate ~memLimit and collectively exhaust host RAM before any single
	// one is interrupted. This semaphore makes N deterministic.
	maxConcurrentScripts = 8

	// globalHeapCapBytes is an absolute aggregate ceiling for the watchdog. Even at
	// high concurrency the combined heap-growth budget (memLimit*N) is capped here
	// so the process cannot be OOM-killed by the concurrency scaling.
	globalHeapCapBytes = 1024 * 1024 * 1024 // 1 GiB
)

// scriptSem bounds total concurrent script executions process-wide. It is a
// package global (not per-executor) because callers create a fresh JSExecutor per
// invocation, so a per-instance limit would not bound aggregate concurrency.
var scriptSem = make(chan struct{}, maxConcurrentScripts)

type ContextKey string

const ContextVariablesKey ContextKey = "context_variables"

var (
	ErrScriptTooLarge = errors.New("script exceeds maximum size")
	ErrTimeout        = errors.New("script execution timed out")
	ErrMemoryLimit    = errors.New("script exceeded memory limit")

	// errScriptPanic is an internal sentinel prefixed onto recovered panics so
	// classifyErr can label the outcome "panic" without changing the message the
	// caller sees. It carries no trailing text so the wrapped message reads
	// "script panic: ...".
	errScriptPanic = errors.New("")
)

// JSExecutor runs tenant JavaScript in a sandboxed goja VM with multiple layers of protection.
//
// K4 Hardening: Goja sandbox restrictions are documented and enforced:
//  1. Built-in Restrictions: Only Math, JSON, and context variables are exposed.
//     Dangerous built-ins (require, process, fs, eval, Function constructor, etc.) are NOT exposed.
//     Use vm.Set() explicitly for each safe global to prevent sandbox escape.
//  2. Call Stack Bound: SetMaxCallStackSize(2000) prevents infinite recursion OOM.
//  3. Execution Timeout: Script execution is interrupted after a configurable timeout.
//  4. Memory Watchdog: Heap growth is monitored; scripts exceeding the limit are interrupted.
//
// Together these prevent:
// - Sandbox escape via reflect or prototype pollution (no dangerous builtins exposed)
// - Runaway recursion (stack depth capped)
// - Long-running scripts (timeout interrupt)
// - Memory bombs (heap watchdog interrupt)
//
// Native-binding invariant: vm.Interrupt() (used by both the timeout and memory
// watchdogs) only fires at JavaScript-level interrupt points, NOT inside native
// Go built-ins bound into the VM (see custom_dynamic.go's storage.get/set/delete).
// Therefore EVERY native function injected into a script MUST be strictly
// non-blocking, bounded, and trivially cheap, and MUST NOT re-enter the VM. A
// native binding that blocks or spins cannot be interrupted: the execution
// goroutine wedges permanently (Go cannot force-kill goroutines). The caller is
// still unblocked via runCtx (see step 4) and such wedged executions are counted
// by scriptExecutionsWedged so the leak is observable.
type JSExecutor struct {
	Timeout time.Duration

	// MemoryLimitBytes is the per-execution heap-growth ceiling enforced by a
	// best-effort watchdog goroutine. When HeapAlloc grows by more than this many
	// bytes beyond the baseline captured at the start of execution, the VM is
	// interrupted with ErrMemoryLimit. Zero or negative selects
	// DefaultMemoryLimitBytes.
	MemoryLimitBytes uint64

	// maxScriptBytes caps the source-byte length accepted by Run. Zero selects
	// MaxScriptBytes.
	maxScriptBytes int

	// callStackSize caps JavaScript call depth (goja SetMaxCallStackSize). Zero
	// or negative selects MaxCallStackSize.
	callStackSize int

	// pollInterval is how often the heap watchdog samples process memory. Zero or
	// negative selects memoryPollInterval.
	pollInterval time.Duration

	// inflight tracks the number of concurrent Run calls in progress. The memory
	// watchdog scales the effective limit by this count to avoid false positives
	// when peer scripts' allocations inflate the process-wide HeapAlloc delta.
	inflight atomic.Int64
}

// Option configures a JSExecutor at construction. Operators can tighten limits
// for hostile tenants or relax MaxScriptBytes for legitimate large transforms
// without recompiling, by wiring these from the platform config layer. All
// values default to the package consts when unset. Note this tunes per-executor,
// not per-tenant; per-tenant tuning would require a richer wiring not modelled
// here.
type Option func(*JSExecutor)

// WithMaxScriptBytes overrides the maximum accepted script size. Non-positive
// values are ignored (the default is retained).
func WithMaxScriptBytes(n int) Option {
	return func(e *JSExecutor) {
		if n > 0 {
			e.maxScriptBytes = n
		}
	}
}

// WithMemoryLimitBytes overrides the per-execution heap-growth ceiling. Zero is
// ignored (the default is retained).
func WithMemoryLimitBytes(n uint64) Option {
	return func(e *JSExecutor) {
		if n > 0 {
			e.MemoryLimitBytes = n
		}
	}
}

func NewJSExecutor(opts ...Option) *JSExecutor {
	cfg := DefaultSandboxConfig()
	e := &JSExecutor{
		Timeout:          cfg.Timeout,
		MemoryLimitBytes: cfg.MemoryLimitBytes,
		maxScriptBytes:   cfg.MaxScriptBytes,
		callStackSize:    cfg.CallStackSize,
		pollInterval:     cfg.PollInterval,
	}
	for _, opt := range opts {
		opt(e)
	}
	return e
}

// Run executes script with json bound as a global variable. Returns the last
// expression value marshalled to JSON-compatible Go values.
func (e *JSExecutor) Run(ctx context.Context, script string, jsonInput any) (any, error) {
	cfg := e.sandboxConfig()
	if len(script) > cfg.MaxScriptBytes {
		return nil, ErrScriptTooLarge
	}

	// Bound total concurrent executions process-wide so the watchdog's per-script
	// budget cannot aggregate into a host OOM. Respect ctx cancellation while
	// waiting for a slot.
	release, err := acquireScriptSlot(ctx)
	if err != nil {
		return nil, err
	}
	var releaseOnce sync.Once
	releaseSlot := func() { releaseOnce.Do(release) }

	runner, err := isolatedRunner()
	if err != nil {
		releaseSlot()
		return nil, err
	}
	if runner != "" {
		defer releaseSlot()
		return e.runIsolated(ctx, runner, cfg, script, jsonInput)
	}
	return e.runInProcess(ctx, cfg, script, jsonInput, releaseSlot)
}

// runInProcess runs script in a goja VM of this process. The limits it sets
// hold for JavaScript-level work only: a native built-in (String.repeat, a
// spread of a huge sparse array, JSON.stringify) allocates without returning
// to the VM, so only process isolation (runIsolated) contains it.
// releaseSlot is called only after the worker goroutine actually exits (or
// before it is spawned), so wedged scripts cannot leak unbounded goroutines.
func (e *JSExecutor) runInProcess(ctx context.Context, cfg SandboxConfig, script string, jsonInput any, releaseSlot func()) (any, error) {
	start := time.Now()
	handedOff := false

	// Track concurrent executions so the memory watchdog can scale its limit
	// proportionally, avoiding false positives from peer scripts' allocations.
	e.inflight.Add(1)
	defer func() {
		if !handedOff {
			e.inflight.Add(-1)
			releaseSlot()
		}
	}()

	timeout := executionTimeout(ctx, cfg.Timeout)

	// 1. Initialize Goja runtime on the main runner thread so we can safely interrupt it
	vm := goja.New()
	vm.SetFieldNameMapper(goja.UncapFieldNameMapper())
	e.applyVMSandboxLimits(vm, cfg)

	if err := bindVMGlobals(ctx, vm, jsonInput); err != nil {
		return nil, err
	}

	type result struct {
		val any
		err error
	}
	done := make(chan result, 1)

	// Create a context for the runner execution
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	startVMInterruptWatchdog(runCtx, vm)

	baselineBytes := readHeapObjectsBytes()
	stopWatch := make(chan struct{})
	defer close(stopWatch)
	e.startHeapWatchdog(runCtx, vm, cfg.MemoryLimitBytes, cfg.PollInterval, baselineBytes, stopWatch)

	// 3. Execute the script asynchronously
	handedOff = true
	go func() {
		defer func() {
			e.inflight.Add(-1)
			releaseSlot()
		}()
		defer func() {
			if r := recover(); r != nil {
				done <- result{err: fmt.Errorf("%wscript panic: %v", errScriptPanic, r)}
			}
		}()
		val, err := vm.RunString(wrapScriptIIFE(script))
		if err != nil {
			done <- result{err: err}
			return
		}
		exported := val.Export()
		done <- result{val: exported}
	}()

	// 4. Await result or interruption.
	//
	// Select on runCtx.Done() in addition to the result channel so the caller is
	// never wedged even when RunString never returns (e.g. the script is blocked
	// inside a native Go binding, which vm.Interrupt cannot reach). runCtx already
	// folds in both the executor timeout and any tighter parent deadline (see
	// above), so this branch fires on timeout AND on parent cancellation. `done`
	// is buffered (size 1), so the abandoned goroutine's eventual send never
	// blocks — no additional leak beyond the already-wedged goroutine, which is
	// counted by scriptExecutionsWedged for observability. NOTE: this does NOT
	// prevent the goroutine leak (Go cannot force-kill goroutines); it only
	// unblocks the caller and makes such leaks measurable.
	select {
	case res := <-done:
		if res.err != nil {
			return nil, e.classifyErr(ctx, res.err, len(script), start)
		}
		out, err := normalizeExport(res.val)
		if err != nil {
			observeScriptOutcome("error", start)
			return nil, err
		}
		observeScriptOutcome("success", start)
		return out, nil
	case <-runCtx.Done():
		observeScriptOutcome("timeout", start)
		// The watchdog interrupts the VM at this same instant, so an ordinary
		// timeout returns a moment later. Only a script that still has not
		// returned after the grace is wedged; counting every timeout reported
		// a leaked goroutine for each one.
		select {
		case <-done:
			return nil, ErrTimeout
		case <-time.After(interruptGrace):
		}
		scriptExecutionsWedged.Inc()
		logging.InfraEvent(ctx, slog.LevelWarn, "scripting.execution.wedged",
			slog.Int("script_bytes", len(script)),
			slog.Duration("duration", time.Since(start)),
			slog.String("failure_context", "RunString did not return after interrupt; caller unblocked, goroutine leaked"),
			slog.String(logging.FieldFailureLocation, "scripting.JSExecutor.Run"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
			slog.String("module", "scripting"),
			slog.String("operation", "run"),
		)
		return nil, ErrTimeout
	}
}

// interruptGrace is how long an interrupted script gets to return before its
// execution counts as wedged.
const interruptGrace = 250 * time.Millisecond

func (e *JSExecutor) RunWithTimeoutMs(ctx context.Context, script string, jsonInput any, timeoutMs int) (any, error) {
	if timeoutMs > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(timeoutMs)*time.Millisecond)
		defer cancel()
	}
	return e.Run(ctx, script, jsonInput)
}
