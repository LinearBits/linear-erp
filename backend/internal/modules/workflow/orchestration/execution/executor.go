package execution

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/expressions"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// resolveWorkflowScope returns tenant/company IDs for a run. GetWorkflow and
// ListWorkflows omit scope columns from workflowSelectCols, so scheduled and
// event-triggered runs must fall back to the execution context scope.
func resolveWorkflowScope(ctx context.Context, wf *wftypes.Workflow) (tenantID, companyID string) {
	scope := tenant.FromContext(ctx)
	tenantID = wf.TenantID
	companyID = wf.CompanyID
	if tenantID == "" {
		tenantID = scope.TenantID
	}
	if companyID == "" {
		companyID = scope.CompanyID
	}
	return tenantID, companyID
}

// maxNodesPerRun caps how many nodes a single workflow run may execute. Even
// with an acyclic graph, a maliciously large or generated workflow could chain
// thousands of node executions and exhaust resources. The executor aborts the
// run with a clear error once this many nodes have been executed. The value is
// well above any realistic hand-built workflow.
const maxNodesPerRun = 500

// RuntimeVersion identifies the runtime implementation; recorded on executions.
const RuntimeVersion = "go-runtime/1"

// Executor runs workflows against a node registry in topological order,
// threading each node's outputs to downstream node inputs along graph edges.
type Executor struct {
	registry *nodes.Registry
	env      any
	policy   wftypes.RunPolicy
}

// NewExecutor builds an Executor. If registry is nil, nodes.Default is used.
func NewExecutor(registry *nodes.Registry, env any) *Executor {
	if registry == nil {
		registry = nodes.Default
	}
	return &Executor{registry: registry, env: env, policy: wftypes.DefaultRunPolicy()}
}

// Env returns the executor's default environment payload.
func (e *Executor) Env() any {
	return e.env
}

// ExecuteWithEnv runs the workflow with a caller-supplied env instead of the
// executor's default. It works on a copy of the executor, so concurrent calls
// never share an env.
func (e *Executor) ExecuteWithEnv(ctx context.Context, wf *wftypes.Workflow, env any) (*wftypes.WorkflowExecution, error) {
	scoped := *e
	scoped.env = env
	return scoped.Execute(ctx, wf)
}

// Execute runs the workflow synchronously and returns the resulting execution
// record. A node-level failure does not return a Go error; it is captured on
// the corresponding NodeExecution and surfaces as an "error" overall status.
// A Go error is returned only for structural problems (e.g. a cyclic graph),
// in which case a non-nil execution record describing the failure is also
// returned.
//
// The run is bounded by the policy's run timeout (or the caller's earlier
// deadline). A run that hits it ends with status "error" and a message naming
// the limit; a run whose context was cancelled ends "cancelled". Either way
// every node the run did not reach is recorded as skipped with the reason.
//
// Caller-supplied RunOptions are read from ctx and belong to this run alone:
// the context nodes, hooks and observers receive no longer carries them, so a
// run a node starts on its own context (a logic graph evaluated from an ERP
// service, for example) gets its own id and is never reported to this run's
// observer.
func (e *Executor) Execute(ctx context.Context, wf *wftypes.Workflow) (*wftypes.WorkflowExecution, error) {
	opts, ctx := takeRunOptions(ctx)
	started := time.Now()
	limit := runLimit(ctx, started, e.policy.RunTimeout)
	ctx, cancel := context.WithTimeout(ctx, e.policy.RunTimeout)
	defer cancel()

	r := e.newRun(ctx, wf, opts, started, limit)

	order, err := wftypes.TopoSort(wf.Nodes, wf.Edges)
	if err != nil {
		r.exec.Error = err.Error()
		r.finish(ctx)
		return r.exec, err
	}
	r.graph.setOrder(order)
	r.observer.RunStarted(context.WithoutCancel(ctx), r.info, order)
	r.walk(ctx, order)
	r.finish(ctx)
	return r.exec, nil
}

// run is the state of one workflow execution.
type run struct {
	executor *Executor
	wf       *wftypes.Workflow
	exec     *wftypes.WorkflowExecution
	info     RunInfo
	meta     templateMeta
	observer RunObserver
	graph    graphIndex
	// limit is the run's time budget, quoted when the run times out.
	limit time.Duration

	outputs  map[string]map[string]any
	failed   map[string]bool
	skipped  map[string]bool
	executed int
	// stopped is the reason the run ended before reaching every node
	// (wftypes.SkipRun*), or "".
	stopped string
	// secrets masks the values of secret-typed ports in the run's records.
	secrets *runSecrets

	// resume holds the earlier run this one continues (nil for a run from the
	// start) and redone the nodes whose outcome is not that run's: a node that
	// depends on one of them cannot be reused.
	resume *Resume
	redone map[string]bool
}

// A caller may have used up to one tenth of the policy's run timeout before
// the run starts while its deadline still counts as the policy's. The run
// service puts the policy's own timeout on the context and then reserves and
// marks the run before the executor sees it, so the deadline that arrives
// here is the policy limit less that bookkeeping, not a shorter limit.
const callerHeadStartDivisor = 10

// runLimit is the time budget a timeout message names: the policy's run
// timeout, or what the caller's context leaves when that is materially less.
func runLimit(ctx context.Context, started time.Time, policyLimit time.Duration) time.Duration {
	deadline, bounded := ctx.Deadline()
	if !bounded {
		return policyLimit
	}
	remaining := deadline.Sub(started)
	if remaining >= policyLimit-policyLimit/callerHeadStartDivisor {
		return policyLimit
	}
	return remaining.Round(10 * time.Millisecond)
}

func (e *Executor) newRun(ctx context.Context, wf *wftypes.Workflow, opts RunOptions, started time.Time, limit time.Duration) *run {
	tenantID, companyID := resolveWorkflowScope(ctx, wf)
	info := RunInfo{
		ExecutionID: opts.ExecutionID,
		WorkflowID:  wf.ID,
		TenantID:    tenantID,
		CompanyID:   companyID,
		Mode:        opts.Mode,
	}
	if info.ExecutionID == "" {
		info.ExecutionID = uuid.New().String()
	}
	if info.Mode == "" {
		info.Mode = wftypes.ExecutionModeManual
		if env, ok := e.env.(nodes.Env); ok && env.TestRun {
			info.Mode = wftypes.ExecutionModeTest
		}
	}
	// The record keeps the whole definition, annotations included, so a run
	// view can draw the canvas the run was made from.
	definition := wf.Graph()
	return &run{
		executor: e,
		wf:       wf,
		exec: &wftypes.WorkflowExecution{
			ID:             info.ExecutionID,
			WorkflowID:     wf.ID,
			Status:         wftypes.StatusExecuting,
			NodeExecutions: []wftypes.NodeExecution{},
			Definition:     &definition,
			RuntimeVersion: RuntimeVersion,
			StartedAt:      &started,
			TenantID:       tenantID,
			CompanyID:      companyID,
		},
		info: info,
		meta: runMeta(wftypes.RunIdentity{
			WorkflowID: wf.ID, WorkflowName: wf.Name, WorkflowActive: wf.Enabled,
			ExecutionID: info.ExecutionID, Mode: info.Mode,
		}),
		observer: guardObserver(opts.Observer),
		graph:    newGraphIndex(wf.Nodes, wf.Edges, e.registry),
		limit:    limit,
		outputs:  make(map[string]map[string]any, len(wf.Nodes)),
		failed:   make(map[string]bool),
		skipped:  make(map[string]bool),
		secrets:  newRunSecrets(),
		resume:   opts.Resume,
		redone:   make(map[string]bool),
	}
}

// walk executes the nodes in order until the graph is done or the run stops.
func (r *run) walk(ctx context.Context, order []string) {
	for i, id := range order {
		if r.stopped == "" {
			r.stopped = stopReason(ctx)
		}
		if r.stopped != "" {
			r.skipUnreached(ctx, order[i:])
			return
		}
		node := r.graph.nodes[id]
		if earlier, reusable := r.reusable(id); reusable {
			r.reuse(ctx, earlier)
			continue
		}
		if reason := skipReason(node, r.graph.inbound[id], r.outputs, r.failed, r.skipped); reason != "" {
			r.skipped[id] = true
			// Skipped again is the earlier run's outcome; skipped for the first
			// time is a new one.
			r.redone[id] = r.earlierStatus(id) != wftypes.StatusSkipped
			r.record(ctx, wftypes.NodeExecution{NodeID: id, Status: wftypes.StatusSkipped, SkipReason: reason})
			continue
		}
		if r.executed == maxNodesPerRun {
			r.exec.Error = fmt.Sprintf("workflow exceeded the maximum of %d node executions per run", maxNodesPerRun)
			r.stopped = wftypes.SkipRunAborted
			r.skipUnreached(ctx, order[i:])
			return
		}
		r.executed++
		r.redone[id] = true
		r.execute(ctx, node)
	}
}

// earlierStatus is the node's status in the run being resumed ("" when this
// run starts from the beginning or the earlier run has no record of the node).
func (r *run) earlierStatus(id string) string {
	if r.resume == nil {
		return ""
	}
	return r.resume.Nodes[id].Status
}

// reusable returns the earlier run's record of a node whose result this run
// can keep: the node completed there, and no node upstream of it has a
// different outcome now. Every node upstream counts, not only the ones wired
// straight into it: a template reads any of them, also past a node that is
// skipped in both runs.
func (r *run) reusable(id string) (wftypes.NodeExecution, bool) {
	if r.earlierStatus(id) != wftypes.StatusCompleted {
		return wftypes.NodeExecution{}, false
	}
	for _, upstream := range r.graph.ancestors(id) {
		if r.redone[upstream] {
			return wftypes.NodeExecution{}, false
		}
	}
	return r.resume.Nodes[id], true
}

// reuse keeps a node's result from the earlier run: its outputs feed the
// nodes after it and its record says where the result came from. Nothing ran,
// so the record has no timing, attempt or usage of this run. A parked run
// that resumes continues its own record: what its steps did before it parked
// stays as it was.
func (r *run) reuse(ctx context.Context, earlier wftypes.NodeExecution) {
	if outputs, held := r.resume.Outputs[earlier.NodeID]; held {
		r.outputs[earlier.NodeID] = outputs
		r.secrets.recordOutputs(earlier.NodeID, outputs, r.maskedPorts(earlier))
	} else if earlier.Outputs != nil {
		r.outputs[earlier.NodeID] = earlier.Outputs
	}
	if r.resume.ExecutionID == r.info.ExecutionID {
		r.record(ctx, earlier)
		return
	}
	r.record(ctx, wftypes.NodeExecution{
		NodeID:     earlier.NodeID,
		Status:     wftypes.StatusCompleted,
		Inputs:     earlier.Inputs,
		Outputs:    earlier.Outputs,
		Items:      earlier.Items,
		Warnings:   earlier.Warnings,
		ReusedFrom: r.resume.ExecutionID,
	})
}

// maskedPorts names the outputs a reused node's record hides, so the records
// of the nodes they feed hide them too.
func (r *run) maskedPorts(earlier wftypes.NodeExecution) map[string]bool {
	node := r.graph.nodes[earlier.NodeID]
	nodeType, _ := r.executor.registry.Lookup(node.Type)
	hidden := cloneNames(secretPorts(nodeType.Outputs, node.Outputs))
	for name, value := range earlier.Outputs {
		if value == redact.Placeholder {
			hidden[name] = true
		}
	}
	return hidden
}

// stopReason says why a run whose context has ended must stop.
func stopReason(ctx context.Context) string {
	switch err := ctx.Err(); {
	case err == nil:
		return ""
	case errors.Is(err, context.DeadlineExceeded):
		return wftypes.SkipRunTimedOut
	default:
		return wftypes.SkipRunCancelled
	}
}

// skipUnreached records the nodes the run stopped before, so the record
// accounts for every executable node of the graph.
func (r *run) skipUnreached(ctx context.Context, ids []string) {
	for _, id := range ids {
		r.skipped[id] = true
		r.record(ctx, wftypes.NodeExecution{NodeID: id, Status: wftypes.StatusSkipped, SkipReason: r.stopped})
	}
}

// execute runs one node and folds its outcome into the run.
func (r *run) execute(ctx context.Context, node wftypes.Node) {
	r.observer.NodeStarted(context.WithoutCancel(ctx), r.info, node.ID)
	outcome := r.executor.runNode(ctx, nodeCall{
		node:    node,
		inbound: r.graph.inbound[node.ID],
		outputs: r.outputs,
		scope: newLazyScope(func() expressions.EvalContext {
			return r.graph.evalContext(node.ID, r.outputs, true, r.executor.env, r.meta)
		}),
		env:      r.executor.env,
		run:      r.info,
		runLimit: r.limit,
		secrets:  r.secrets,
	})
	ne := outcome.execution
	r.exec.Usage += ne.Usage
	if outcome.outputs != nil {
		r.outputs[node.ID] = outcome.outputs
	}
	r.record(ctx, ne)

	if ne.Status == wftypes.StatusWaiting {
		// The run parks here: it stops, and the steps it did not reach run
		// when it is resumed.
		r.stopped = wftypes.SkipRunWaiting
		return
	}
	if outcome.handled || ne.Status != wftypes.StatusError {
		// Completed, or failed onto its error exit: the run goes on.
		return
	}
	r.failed[node.ID] = true
	switch ne.ErrorCode {
	case wftypes.NodeErrRunTimeout:
		r.stopped = wftypes.SkipRunTimedOut
	case wftypes.NodeErrRunCancelled:
		r.stopped = wftypes.SkipRunCancelled
	}
	// A node failure is logged with
	// the masking run history applies to error text. A step that waits for a
	// signal outside a process run is an expected outcome (evaluating an
	// approval's logic graph stops there by design), not an infrastructure
	// error: it is logged at info.
	nodeErr := errors.New(redact.String(ne.Error))
	if ne.ErrorCode == wftypes.NodeErrWaitOutsideProcess {
		logging.DomainEvent(ctx, "workflow.executor.node_stopped_at_wait",
			slog.String("workflow_id", r.info.WorkflowID),
			slog.String("execution_id", r.info.ExecutionID),
			slog.String("node_id", node.ID),
			slog.String("node_type", node.Type),
		)
	} else {
		logNodeFailure(ctx, r, node.ID, node.Type, ne.ErrorCode, nodeErr)
	}
}

func logNodeFailure(ctx context.Context, r *run, nodeID, nodeType, code string, nodeErr error) {
	logging.InfraEvent(
		ctx, slog.LevelError, "workflow.executor.node_failed",
		slog.String("workflow_id", r.info.WorkflowID),
		slog.String("execution_id", r.info.ExecutionID),
		slog.String("node_id", nodeID),
		slog.String("node_type", nodeType),
		slog.String("error_code", code),
		logging.ErrorAttr(nodeErr),
		slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(nodeErr))),
		slog.String(logging.FieldFailureLocation, "workflow.Executor.Execute"),
	)
}

// record appends a node execution to the run, writes its audit line and
// tells the observer. Every entry of the record goes through here, so a run
// can be traced node by node from the logs alone.
func (r *run) record(ctx context.Context, ne wftypes.NodeExecution) {
	r.exec.NodeExecutions = append(r.exec.NodeExecutions, ne)
	logging.InfraEvent(
		ctx, slog.LevelInfo, "workflow.executor.node_audit",
		slog.String("workflow_id", r.info.WorkflowID),
		slog.String("execution_id", r.info.ExecutionID),
		slog.String("tenant_id", r.info.TenantID),
		slog.String("company_id", r.info.CompanyID),
		slog.String("node_id", ne.NodeID),
		slog.String("node_type", r.graph.nodes[ne.NodeID].Type),
		slog.String("status", ne.Status),
		slog.String("skip_reason", ne.SkipReason),
		slog.Int("attempt", ne.Attempt),
		slog.Int64("duration_ms", ne.DurationMs),
		slog.Int("usage", ne.Usage),
		slog.String("error_code", ne.ErrorCode),
		slog.String("error", redact.String(ne.Error)),
	)
	r.observer.NodeFinished(context.WithoutCancel(ctx), r.info, ne)
}

// finish settles the run's status and error and reports its end.
func (r *run) finish(ctx context.Context) {
	ended := time.Now()
	r.exec.EndedAt = &ended
	// The record masks what secret-typed ports carried; a caller that answers
	// with a node's result needs what the node really produced.
	r.exec.Results = r.outputs
	switch {
	case r.exec.Error != "":
		// A structural error or the node cap already explains the run.
		r.exec.Status = wftypes.StatusError
	case r.stopped == wftypes.SkipRunTimedOut:
		r.exec.Status = wftypes.StatusError
		r.exec.Error = runTimeoutMessage(r.limit)
	case r.stopped == wftypes.SkipRunCancelled:
		r.exec.Status = wftypes.StatusCancelled
	case len(r.failed) > 0:
		r.exec.Status = wftypes.StatusError
		r.exec.Error = lastNodeExecutionError(r.exec.NodeExecutions)
	case r.stopped == wftypes.SkipRunWaiting:
		r.exec.Status = wftypes.StatusWaiting
	default:
		r.exec.Status = wftypes.StatusCompleted
	}
	observability.RecordWorkflowExecution(r.exec.Status)

	// The run's own context may be the reason it ended; the observer still
	// has to hear about it.
	r.observer.RunFinished(context.WithoutCancel(ctx), r.info, r.exec)
}
