package execution

import (
	"context"
	"fmt"
	"log/slog"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// RunOptions are the per-run settings a caller hands to Execute and
// ExecuteWithEnv. They travel on the context (see WithRunOptions), the way
// net/http/httptrace attaches a client trace, so every entry point that
// reaches the executor can set them without changing its signature.
type RunOptions struct {
	// ExecutionID is the id the run is stored under. Plugin hooks, audit
	// logs, observer callbacks and the execution.id template variable all
	// carry it, so they can be matched to the run the user sees. When empty
	// the executor generates one and returns it on the execution record.
	ExecutionID string
	// Mode says how the run started (wftypes.ExecutionMode*) and is exposed
	// to templates as execution.mode. When empty it is "test" for a test run
	// and "manual" otherwise.
	Mode string
	// Observer receives the run's progress. Nil means nobody is watching.
	Observer RunObserver
	// Resume makes the run continue an earlier run of the same graph instead
	// of starting over. Nil runs every node.
	Resume *Resume
}

// Resume carries the results of an earlier run into a new one, so a retry can
// pick up after the last step that worked. A node is reused, not executed,
// when the earlier run completed it and nothing it depends on runs again; its
// stored outputs feed the nodes after it. Every other node (the one that
// failed, the ones skipped because of it, the ones the run never reached, and
// whatever depends on a node that runs again) is evaluated as usual.
//
// The caller vouches that Nodes come from a run of this very graph and that
// their outputs are complete, or given in Outputs: a value that was masked
// when the run was stored would be handed to the next node as the mask.
type Resume struct {
	// ExecutionID is the run the results come from; reused node records name it.
	ExecutionID string
	// Nodes are that run's node records by node id.
	Nodes map[string]wftypes.NodeExecution
	// Outputs are the real outputs, by node id, of the nodes whose record is
	// masked. They feed the nodes after them; the records stay masked.
	Outputs map[string]map[string]any
}

type runOptionsKey struct{}

// WithRunOptions returns a context that carries opts to the run started on it.
// The run consumes them: a run one of its nodes starts does not see them.
func WithRunOptions(ctx context.Context, opts RunOptions) context.Context {
	return context.WithValue(ctx, runOptionsKey{}, opts)
}

// takeRunOptions returns the options ctx carries and a context that no longer
// carries them. Options describe one run; whatever that run starts further
// down the same context must not inherit its id or its observer.
func takeRunOptions(ctx context.Context) (RunOptions, context.Context) {
	opts, carried := ctx.Value(runOptionsKey{}).(RunOptions)
	if !carried {
		return RunOptions{}, ctx
	}
	return opts, context.WithValue(ctx, runOptionsKey{}, RunOptions{})
}

// RunInfo identifies a run in RunObserver callbacks.
type RunInfo struct {
	ExecutionID string
	WorkflowID  string
	TenantID    string
	CompanyID   string
	Mode        string
}

// RunObserver is told about a run while it happens, so a caller can persist
// node records as they are produced or push them to a live view instead of
// waiting for the finished execution record.
//
// Calls arrive in order, on the goroutine that runs the workflow, and a slow
// observer slows the run. RunStarted comes first, with the ids of the nodes
// the run will visit in execution order; it is not called for a graph that
// cannot be ordered (a cycle), which goes straight to RunFinished.
// NodeFinished is called once for every entry of the record's NodeExecutions,
// including skipped nodes, nodes the run never reached and nodes reused from
// an earlier run. NodeStarted precedes it only for nodes that began
// executing. The context of a callback is never cancelled by the run's own
// timeout or cancellation, so a final write can still be made after the run
// was stopped.
type RunObserver interface {
	RunStarted(ctx context.Context, run RunInfo, plan []string)
	NodeStarted(ctx context.Context, run RunInfo, nodeID string)
	NodeFinished(ctx context.Context, run RunInfo, node wftypes.NodeExecution)
	RunFinished(ctx context.Context, run RunInfo, exec *wftypes.WorkflowExecution)
}

// NoopRunObserver ignores every callback. Embed it to implement only part of
// RunObserver.
type NoopRunObserver struct{}

func (NoopRunObserver) RunStarted(context.Context, RunInfo, []string)                    {}
func (NoopRunObserver) NodeStarted(context.Context, RunInfo, string)                     {}
func (NoopRunObserver) NodeFinished(context.Context, RunInfo, wftypes.NodeExecution)     {}
func (NoopRunObserver) RunFinished(context.Context, RunInfo, *wftypes.WorkflowExecution) {}

// guardedObserver keeps a panicking observer from taking the run down with
// it: the run's result matters more than the progress report.
type guardedObserver struct {
	inner RunObserver
}

func guardObserver(observer RunObserver) RunObserver {
	if observer == nil {
		return NoopRunObserver{}
	}
	return guardedObserver{inner: observer}
}

func (g guardedObserver) RunStarted(ctx context.Context, run RunInfo, plan []string) {
	defer recoverObserver(ctx, run, "RunStarted")
	g.inner.RunStarted(ctx, run, plan)
}

func (g guardedObserver) NodeStarted(ctx context.Context, run RunInfo, nodeID string) {
	defer recoverObserver(ctx, run, "NodeStarted")
	g.inner.NodeStarted(ctx, run, nodeID)
}

func (g guardedObserver) NodeFinished(ctx context.Context, run RunInfo, node wftypes.NodeExecution) {
	defer recoverObserver(ctx, run, "NodeFinished")
	g.inner.NodeFinished(ctx, run, node)
}

func (g guardedObserver) RunFinished(ctx context.Context, run RunInfo, exec *wftypes.WorkflowExecution) {
	defer recoverObserver(ctx, run, "RunFinished")
	g.inner.RunFinished(ctx, run, exec)
}

func recoverObserver(ctx context.Context, run RunInfo, callback string) {
	r := recover()
	if r == nil {
		return
	}
	logging.InfraEvent(
		ctx, slog.LevelError, "workflow.executor.observer_panic_recovered",
		slog.String("workflow_id", run.WorkflowID),
		slog.String("execution_id", run.ExecutionID),
		slog.String("callback", callback),
		slog.String("panic", fmt.Sprintf("%v", r)),
		slog.String(logging.FieldErrorKind, string(logging.ErrorKindFatal)),
		slog.String(logging.FieldFailureLocation, "workflow.executor.RunObserver"),
	)
}
