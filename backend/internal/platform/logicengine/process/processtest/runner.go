// Package processtest provides an in-memory process.Runner for tests of the
// modules that start, signal and cancel durable process runs. It keeps the
// rules those modules rely on: runs belong to the tenant and company that
// started them, a run is signalled only at the wait step it is paused on, and
// a finished run cannot be cancelled.
package processtest

import (
	"context"
	"fmt"
	"sync"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Run statuses of the process runner.
const (
	StatusPending   = "pending"
	StatusWaiting   = "waiting"
	StatusSuccess   = "success"
	StatusError     = "error"
	StatusCancelled = "cancelled"
)

// Runner is an in-memory process.Runner. The zero value is not usable; build
// one with Register.
type Runner struct {
	mu   sync.Mutex
	runs map[string]*run
	next int

	// StartOutput, when set, makes a started run finish with that output
	// instead of waiting.
	StartOutput map[string]any
	// StartErr, when set, fails every Start.
	StartErr error
	// WaitNodeID and WaitSignalName are the wait step a started run parks on.
	WaitNodeID     string
	WaitSignalName string
	// WaitContext is what the steps before the wait decided: a waiting run
	// pauses with its input overlaid with these outputs. Nil pauses with the
	// input alone.
	WaitContext map[string]any
	// Source and Revision are the tier and company revision started runs
	// report they run ("" and 0: a platform template).
	Source   string
	Revision int
}

type run struct {
	process.ProcessRun
	scope  tenant.Scope
	input  map[string]any
	answer *process.Answer
}

// Register installs a new Runner as the process runner for the duration of t.
// Started runs wait at step "wait" for the signal "approval.decision".
func Register(t testing.TB) *Runner {
	t.Helper()
	r := &Runner{runs: map[string]*run{}, WaitNodeID: "wait", WaitSignalName: "approval.decision"}
	process.Register(r)
	t.Cleanup(func() { process.Register(nil) })
	return r
}

// Start implements process.Runner.
func (r *Runner) Start(ctx context.Context, logicKey string, input map[string]any, _ string) (*process.ProcessRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.StartErr != nil {
		return nil, r.StartErr
	}
	r.next++
	started := &run{
		ProcessRun: process.ProcessRun{ID: fmt.Sprintf("run-%d", r.next), LogicKey: logicKey, Source: r.Source, Revision: r.Revision},
		scope:      tenant.FromContext(ctx),
		input:      input,
	}
	if r.StartOutput != nil {
		started.Status, started.Output = StatusSuccess, r.StartOutput
	} else {
		started.Status, started.WaitNodeID, started.WaitSignalName = StatusWaiting, r.WaitNodeID, r.WaitSignalName
		started.WaitContext = make(map[string]any, len(input)+len(r.WaitContext))
		for k, v := range input {
			started.WaitContext[k] = v
		}
		for k, v := range r.WaitContext {
			started.WaitContext[k] = v
		}
	}
	r.runs[started.ID] = started
	return snapshot(started), nil
}

// Signal implements process.Runner. Like the runner inside a caller's
// transaction, it leaves the signalled run pending.
func (r *Runner) Signal(ctx context.Context, runID string, answer process.Answer) (*process.ProcessRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	found, err := r.scoped(ctx, runID)
	if err != nil {
		return nil, err
	}
	switch {
	case found.Status != StatusWaiting:
		return nil, apperr.Conflict(fmt.Sprintf("process run is not waiting for a signal (status %s)", found.Status))
	case answer.SignalName != found.WaitSignalName:
		return nil, apperr.Conflict(fmt.Sprintf("process run is waiting for signal %q, not %q", found.WaitSignalName, answer.SignalName))
	case answer.WaitNodeID != "" && answer.WaitNodeID != found.WaitNodeID:
		return nil, apperr.Conflict(fmt.Sprintf("process run is waiting at step %q, not %q", found.WaitNodeID, answer.WaitNodeID))
	}
	found.answer = &answer
	found.Status, found.WaitNodeID, found.WaitSignalName = StatusPending, "", ""
	return snapshot(found), nil
}

// Cancel implements process.Runner.
func (r *Runner) Cancel(ctx context.Context, runID string) (*process.ProcessRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	found, err := r.scoped(ctx, runID)
	if err != nil {
		return nil, err
	}
	switch found.Status {
	case StatusSuccess, StatusError:
		return nil, apperr.Conflict(fmt.Sprintf("process run already finished (status %s)", found.Status))
	}
	found.Status = StatusCancelled
	return snapshot(found), nil
}

// scoped finds a run of the caller's tenant and company.
func (r *Runner) scoped(ctx context.Context, runID string) (*run, error) {
	scope := tenant.FromContext(ctx)
	found, ok := r.runs[runID]
	if !ok || found.scope.TenantID != scope.TenantID || found.scope.CompanyID != scope.CompanyID {
		return nil, apperr.NotFound("process run", runID)
	}
	return found, nil
}

// Status returns the status of a run, whatever scope it belongs to; "" when
// the run does not exist.
func (r *Runner) Status(runID string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if found, ok := r.runs[runID]; ok {
		return found.Status
	}
	return ""
}

// Input returns the input a run was started with.
func (r *Runner) Input(runID string) map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	if found, ok := r.runs[runID]; ok {
		return found.input
	}
	return nil
}

// Answer returns the answer a run was signalled with; nil when it was not.
func (r *Runner) Answer(runID string) *process.Answer {
	r.mu.Lock()
	defer r.mu.Unlock()
	if found, ok := r.runs[runID]; ok {
		return found.answer
	}
	return nil
}

// RunIDs returns the ids of every started run, in start order.
func (r *Runner) RunIDs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]string, 0, len(r.runs))
	for i := 1; i <= r.next; i++ {
		ids = append(ids, fmt.Sprintf("run-%d", i))
	}
	return ids
}

// SetStatus moves a run to status, as something outside the test's subject
// would (an operator cancelling it, the run failing).
func (r *Runner) SetStatus(runID, status string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if found, ok := r.runs[runID]; ok {
		found.Status = status
		if status != StatusWaiting {
			found.WaitNodeID, found.WaitSignalName = "", ""
		}
	}
}

func snapshot(found *run) *process.ProcessRun {
	out := found.ProcessRun
	return &out
}
