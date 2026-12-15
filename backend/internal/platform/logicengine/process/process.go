// Package process is the neutral cross-module entry point for durable logic process runs.
package process

import (
	"context"
	"errors"
	"sync"
)

// ErrNotRegistered is returned when no runner has been wired at startup.
var ErrNotRegistered = errors.New("logicprocessrunner: not registered")

// ProcessRun is a durable logic process execution snapshot.
type ProcessRun struct {
	ID       string
	LogicKey string
	Status   string
	Output   map[string]any
	Error    string
	// WaitNodeID and WaitSignalName identify the wait step a waiting run is
	// paused at; both are empty for a run that is not waiting.
	WaitNodeID     string
	WaitSignalName string
	// WaitContext is what a waiting run decided before it paused: the context
	// its wait step holds, the outputs of the steps before it included. The
	// caller reads the rule's decision from it instead of evaluating again.
	WaitContext map[string]any
	// Source is the tier the run's rule came from (company, tenant or
	// platform) and Revision the company revision number it runs (0 for an
	// inherited template), as a rule evaluation reports them.
	Source   string
	Revision int
}

// Answer is what a waiting run is signalled with.
type Answer struct {
	// SignalName is the signal the run waits for (ProcessRun.WaitSignalName).
	SignalName string
	// WaitNodeID is the wait step being answered (ProcessRun.WaitNodeID). With
	// it, an answer that arrives twice, or after the run moved on, is refused
	// instead of answering a later step that waits for the same signal name.
	WaitNodeID string
	// Payload is merged over the context the wait step paused with.
	Payload map[string]any
}

// Runner starts, signals and cancels durable process-class logic keys in the
// tenant and company of ctx.
//
// When ctx carries a database transaction the run takes part in it: a started,
// signalled or cancelled run is durable only if the caller commits. Start then
// executes the steps up to the first wait inside that transaction; Signal
// records the answer and leaves the steps behind the wait to the process
// worker, which runs them once the transaction has committed.
//
// Signal and Cancel report a run that is unknown in the caller's scope as a
// not-found error and a run that is not waiting for that signal at that step
// (Signal) or has already finished (Cancel) as a conflict error, both
// recognisable with the platform errors package.
type Runner interface {
	Start(ctx context.Context, logicKey string, input map[string]any, idempotencyKey string) (*ProcessRun, error)
	Signal(ctx context.Context, runID string, answer Answer) (*ProcessRun, error)
	Cancel(ctx context.Context, runID string) (*ProcessRun, error)
}

// Registry stores the currently wired durable process runner.
type Registry struct {
	mu  sync.RWMutex
	run Runner
}

func newRegistry() *Registry {
	return &Registry{}
}

var defaultRegistry = newRegistry()

// Register sets the global process runner (typically from the workflow module).
func Register(r Runner) {
	defaultRegistry.Register(r)
}

// Register sets the registry's process runner.
func (r *Registry) Register(run Runner) {
	r.mu.Lock()
	r.run = run
	r.mu.Unlock()
}

// Available reports whether a runner has been registered.
func Available() bool {
	return defaultRegistry.Available()
}

// Available reports whether a runner has been registered.
func (r *Registry) Available() bool {
	return r.runner() != nil
}

func (r *Registry) runner() Runner {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.run
}

// Start runs a process-class logic key synchronously until completion, wait, or error.
func Start(ctx context.Context, logicKey string, input map[string]any, idempotencyKey string) (*ProcessRun, error) {
	return defaultRegistry.Start(ctx, logicKey, input, idempotencyKey)
}

// Start runs a process-class logic key synchronously until completion, wait, or error.
func (r *Registry) Start(ctx context.Context, logicKey string, input map[string]any, idempotencyKey string) (*ProcessRun, error) {
	run := r.runner()
	if run == nil {
		return nil, ErrNotRegistered
	}
	return run.Start(ctx, logicKey, input, idempotencyKey)
}

// Signal answers the wait step a run is paused at and resumes the run.
func Signal(ctx context.Context, runID string, answer Answer) (*ProcessRun, error) {
	return defaultRegistry.Signal(ctx, runID, answer)
}

// Signal answers the wait step a run is paused at and resumes the run.
func (r *Registry) Signal(ctx context.Context, runID string, answer Answer) (*ProcessRun, error) {
	run := r.runner()
	if run == nil {
		return nil, ErrNotRegistered
	}
	return run.Signal(ctx, runID, answer)
}

// Cancel stops a run that has not finished. Cancelling a cancelled run is a no-op.
func Cancel(ctx context.Context, runID string) (*ProcessRun, error) {
	return defaultRegistry.Cancel(ctx, runID)
}

// Cancel stops a run that has not finished. Cancelling a cancelled run is a no-op.
func (r *Registry) Cancel(ctx context.Context, runID string) (*ProcessRun, error) {
	run := r.runner()
	if run == nil {
		return nil, ErrNotRegistered
	}
	return run.Cancel(ctx, runID)
}
