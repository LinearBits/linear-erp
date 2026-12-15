package execution

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/expressions"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// PlannedWaiter is implemented by nodes that pause on purpose (a delay).
// PlannedWait returns how long the node will wait for the given inputs, or an
// error when that wait is not allowed. The executor extends the node's time
// budget to cover the wait.
type PlannedWaiter interface {
	PlannedWait(inputs map[string]any) (time.Duration, error)
}

// nodeCall is one request to execute a node.
type nodeCall struct {
	node wftypes.Node
	// inbound are the edges that end at the node and outputs what the nodes
	// before it produced; together they decide which values edges deliver.
	inbound []wftypes.Edge
	outputs map[string]map[string]any
	// inputs, when set, are used instead of the node's configured values and
	// edges (a test step run with values the user edited).
	inputs *inputBindings
	// scope is the template context of the node, built on first use.
	scope *lazyScope
	// env is the run's environment.
	env any
	// run identifies the run in logs; it is zero outside a run.
	run RunInfo
	// runLimit is the run's time budget, quoted when the run times out while
	// this node is executing. Zero when the node runs outside a run.
	runLimit time.Duration
	// onStart, when set, is called once the inputs are resolved and the node
	// is about to execute, with the inputs as the node's record shows them.
	onStart func(ctx context.Context, inputs map[string]any)
	// secrets masks what the node's record must not show. Nil is replaced by
	// a tracker of this call alone (a node run outside a run).
	secrets *runSecrets
}

// nodeOutcome is the result of one nodeCall.
type nodeOutcome struct {
	execution wftypes.NodeExecution
	// outputs is what downstream nodes may read: the node's outputs when it
	// completed, the items that succeeded when a per-item node failed part
	// of the way, and nil otherwise.
	outputs map[string]any
	// handled is set when the node failed and its failure went down its error
	// exit: the run goes on, and outputs hold the ErrorPort.
	handled bool
}

// metricNodeType is a node type as a metric label: a registered type by its
// id, anything else as "unknown". The type of a node comes from the request
// (a single-node test names any type), so the type as written would be one
// histogram per invented name for the life of the process.
func (e *Executor) metricNodeType(nodeType string) string {
	nt, known := e.registry.Lookup(nodeType)
	if !known {
		return "unknown"
	}
	return nt.ID
}

// runNode executes one node and describes what happened. A full run and a
// single-node test go through it, so both get the same input resolution,
// credential handling, time budget, panic containment and output checks.
func (e *Executor) runNode(ctx context.Context, call nodeCall) nodeOutcome {
	ctx, span := observability.StartSpan(ctx, "workflow.node."+call.node.Type)
	defer span.End()

	if call.secrets == nil {
		call.secrets = newRunSecrets()
	}
	started := time.Now()
	ne := wftypes.NodeExecution{NodeID: call.node.ID, StartedAt: &started, Attempt: 1}
	outputs, failure := e.attempt(ctx, call, &ne)
	// A setting the node cannot use fails its first attempt, so here the
	// settings read fine or the node is not retried.
	settings, _ := ParseNodeSettings(call.node.Metadata, e.policy)
	nodeType, _ := e.registry.Lookup(call.node.Type)
	usage := ne.Usage
	for retry := 1; failure != nil && retry <= settings.Retries && retryable(failure.code) && safeToRepeat(nodeType, failure); retry++ {
		if !pause(ctx, settings.retryWait(retry)) {
			break
		}
		ne = wftypes.NodeExecution{NodeID: call.node.ID, StartedAt: &started, Attempt: retry + 1}
		outputs, failure = e.attempt(ctx, call, &ne)
		usage += ne.Usage
	}
	ne.Usage = usage
	ended := time.Now()
	ne.EndedAt = &ended
	ne.DurationMs = ended.Sub(started).Milliseconds()
	observability.RecordWorkflowNodeDuration(e.metricNodeType(call.node.Type), ended.Sub(started))

	if park, parks := nodes.ParkOf(outputs); parks && failure == nil {
		// The step waits for something outside the run: its record shows
		// what, and nothing downstream may read a result it does not have.
		ne.Status = wftypes.StatusWaiting
		ne.Outputs, ne.Items = park, nil
		return nodeOutcome{execution: ne}
	}
	if failure == nil {
		ne.Status = wftypes.StatusCompleted
		return nodeOutcome{execution: ne, outputs: outputs}
	}
	ne.Status = wftypes.StatusError
	ne.Error, ne.ErrorCode, ne.ErrorParams = call.secrets.scrubText(failure.message), failure.code, failure.params
	observability.RecordSpanError(span, failure)
	outcome := nodeOutcome{execution: ne, outputs: outputs}
	if settings.ErrorPath && failure.code != wftypes.NodeErrRunTimeout && failure.code != wftypes.NodeErrRunCancelled {
		// The failure is the step's result: the steps on its error exit read it.
		outcome.handled = true
		outcome.outputs = map[string]any{ErrorPort: map[string]any{"message": ne.Error, "code": ne.ErrorCode}}
	}
	return outcome
}

// safeToRepeat reports whether another attempt of a failed step cannot
// repeat what the failed one did: always for a node without side effects; for
// one with side effects only when the node says nothing was delivered. A
// once-per-item step's failure is never that: the items that went through
// would be sent again.
func safeToRepeat(nodeType nodes.NodeType, failure *nodeFailure) bool {
	return !nodeType.SideEffects || failure.notDelivered
}

// pause waits d, or until ctx ends; it reports whether the wait ran its course.
func pause(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// attempt performs one execution of the node, filling the inputs, outputs,
// items, warnings and usage of ne. It returns the outputs downstream nodes
// may read and the failure, if any.
//
// What ne shows is a record, not what the node worked with: values on
// secret-typed ports are masked in it (see runSecrets), while the node and
// the nodes after it get the real ones.
func (e *Executor) attempt(ctx context.Context, call nodeCall, ne *wftypes.NodeExecution) (map[string]any, *nodeFailure) {
	var warnings nodeWarnings
	ready, inputs, failure := e.prepare(ctx, call, &warnings)
	ne.Warnings = warnings.sorted()
	ne.Inputs = call.secrets.recordInputs(inputs, ready.secretInputs, call.inbound)
	if failure != nil {
		return nil, failure
	}
	budget := e.policy.NodeBudget(ready.settings.Timeout, ready.plannedWait)
	nodeCtx, cancel := context.WithTimeout(ready.ctx, budget)
	defer cancel()

	if call.onStart != nil {
		call.onStart(ready.ctx, ne.Inputs)
	}
	res, perItem, failure := contain(ctx, call, func() (nodes.NodeResult, *perItemRecord, *nodeFailure) {
		return ready.execute(nodeCtx, call.node, inputs, &warnings, call.secrets)
	})
	ne.Warnings = warnings.sorted()
	ne.Usage = res.Usage()
	if failure != nil {
		failure = interruption(ctx, nodeCtx, budget, call.runLimit, failure)
	}
	// Whatever the node built its result from, the run carries plain JSON
	// values: the same thing a stored run gives back.
	outputs := nodes.NormalizeOutputs(res.Outputs)
	if invalid := invalidOutput(outputs); invalid != nil {
		if failure == nil {
			failure = invalid
		}
		return nil, failure
	}
	if perItem != nil {
		// The node's secret-typed outputs are inside its items, where each
		// was masked as its item finished. What the items brought to light
		// (a later item's secret, a secret-typed input resolved per item) is
		// scrubbed here from the whole record, the inputs included: they
		// were recorded before the first item ran.
		shown := outputs
		if perItem.masked {
			shown = nodes.NormalizeOutputs(map[string]any{itemsInput: perItem.succeeded})
		}
		ne.Inputs = call.secrets.maskPorts(ne.Inputs, nil)
		ne.Outputs = call.secrets.maskPorts(shown, nil)
		ne.Items = call.secrets.scrubItems(perItem.items)
	} else {
		ne.Outputs = call.secrets.recordOutputs(call.node.ID, outputs, ready.secretOutputs)
		if failure == nil {
			// The items of a node that ran once are its own "items" output,
			// or its outputs as one item: as recorded, so a masked value
			// stays masked.
			ne.Items = buildExecutionItems(ne.Outputs, nil)
		}
	}
	if failure != nil {
		partial, _ := partialNodeOutputs(outputs)
		return partial, failure
	}
	return outputs, nil
}

// readyNode is a node that passed every check and can execute.
type readyNode struct {
	instance nodes.ExecutableNode
	settings NodeSettings
	inputs   inputBindings
	// items is the list a per-item node iterates.
	items []any
	// plannedWait is how long the node will pause on purpose.
	plannedWait time.Duration
	// ctx and env are what the node executes with: the run parameters and the
	// node's credential are in place.
	ctx context.Context
	env any
	// scope is the template context a per-item node resolves each item in.
	scope *lazyScope
	// secretInputs and secretOutputs name the node's secret-typed ports.
	secretInputs  map[string]bool
	secretOutputs map[string]bool
}

// prepare does everything that can refuse a node before it runs: its
// settings, its credential, its inputs and their templates, its type and its
// required inputs. The second result is the inputs as far as preparation got:
// resolved when it succeeded, as configured otherwise and for a per-item node
// (which resolves them once per item).
func (e *Executor) prepare(ctx context.Context, call nodeCall, warnings *nodeWarnings) (readyNode, map[string]any, *nodeFailure) {
	node := call.node
	ready := readyNode{scope: call.scope}
	nodeType, described := e.registry.Lookup(node.Type)
	ready.secretInputs = secretPorts(nodeType.Inputs, node.Inputs)
	ready.secretOutputs = secretPorts(nodeType.Outputs, node.Outputs)

	settings, err := ParseNodeSettings(node.Metadata, e.policy)
	if err != nil {
		params := map[string]any{}
		var settingErr *SettingError
		if errors.As(err, &settingErr) {
			params["setting"] = settingErr.Key
		}
		return ready, nil, &nodeFailure{code: wftypes.NodeErrInvalidSettings, message: err.Error(), params: params}
	}
	ready.settings = settings

	ready.ctx, ready.env, _ = e.prepareNodeRunEnv(ctx, node, call.env)
	var failure *nodeFailure
	if call.inputs != nil {
		ready.inputs = *call.inputs
	} else if ready.inputs, failure = collectInputBindings(node, call.inbound, call.outputs); failure != nil {
		return ready, nil, failure
	}
	if described {
		ready.inputs.text = textInputs(nodeType)
	}
	inputs := ready.inputs.asConfigured()
	if settings.PerItem {
		if ready.items, failure = itemList(ready.inputs, call.scope, warnings); failure != nil {
			return ready, inputs, failure
		}
	} else if resolved, failure := ready.inputs.resolve(call.scope, warnings); failure != nil {
		return ready, inputs, failure
	} else {
		inputs = resolved
	}

	instance, known := e.registry.Create(node.Type)
	if !known {
		return ready, inputs, &nodeFailure{
			code:    wftypes.NodeErrUnknownType,
			message: fmt.Sprintf("unknown node type %q", node.Type),
			params:  map[string]any{"nodeType": node.Type},
		}
	}
	ready.instance = instance
	if described {
		if name, missing := missingRequiredNodeInput(ready.inputs, settings.PerItem, nodeType.Inputs); missing {
			return ready, inputs, &nodeFailure{
				code:    wftypes.NodeErrRequiredInput,
				message: fmt.Sprintf("required input %q is missing", name),
				params:  map[string]any{"input": name},
			}
		}
	}
	if waiter, waits := instance.(PlannedWaiter); waits && !settings.PerItem {
		if ready.plannedWait, err = waiter.PlannedWait(inputs); err != nil {
			return ready, inputs, &nodeFailure{code: wftypes.NodeErrFailed, message: err.Error()}
		}
	}
	return ready, inputs, nil
}

// execute runs the node: once with its resolved inputs, or once per item. The
// record it returns is that of a per-item run, nil for a node that ran once.
func (r readyNode) execute(ctx context.Context, node wftypes.Node, inputs map[string]any, warnings *nodeWarnings, secrets *runSecrets) (nodes.NodeResult, *perItemRecord, *nodeFailure) {
	if r.settings.PerItem {
		perItem := perItemRun{
			instance: r.instance, node: node, settings: r.settings, inputs: r.inputs,
			scope: r.scope, env: r.env, warnings: warnings,
			secrets: secrets, secretInputs: r.secretInputs, secretOutputs: r.secretOutputs,
		}
		return perItem.execute(ctx, r.items)
	}
	res, failure := executeOnce(r.instance, nodes.NodeContext{
		Inputs:   inputs,
		Env:      r.env,
		Ctx:      ctx,
		Outputs:  ToNodeParams(node.Outputs),
		Metadata: node.Metadata,
	})
	return res, nil, failure
}

// executeOnce runs the node a single time.
func executeOnce(instance nodes.ExecutableNode, nc nodes.NodeContext) (nodes.NodeResult, *nodeFailure) {
	res, err := instance.Execute(nc)
	switch {
	case err != nil:
		return res, &nodeFailure{code: wftypes.NodeErrFailed, message: err.Error()}
	case res.Error != "":
		return res, &nodeFailure{code: wftypes.NodeErrFailed, message: res.Error, notDelivered: res.NotDelivered}
	}
	if failure := waitOutsideProcess(res.Outputs); failure != nil {
		return nodes.NodeResult{Cost: res.Usage()}, failure
	}
	return res, nil
}

// waitOutsideProcess is the failure of a node that asked to pause for a
// signal (the nodes.ProcessPause* outputs) here, where nothing can wait: only
// the durable process runner honours a pause, and an automation run or the
// evaluation of a logic graph runs straight through. Without it the step
// would count as completed although it produced no result, and everything
// after it would silently be skipped.
func waitOutsideProcess(outputs map[string]any) *nodeFailure {
	if paused, _ := outputs[nodes.ProcessPauseOutput].(bool); !paused {
		return nil
	}
	signal, _ := outputs[nodes.ProcessPauseSignalOutput].(string)
	return &nodeFailure{
		code: wftypes.NodeErrWaitOutsideProcess,
		message: fmt.Sprintf(
			"this step waits for the signal %q, which only a process run can deliver; here the run cannot pause, so the step has no result",
			signal,
		),
		params: map[string]any{"signalName": signal},
	}
}

// contain runs a node body behind a recover, so a panicking node fails only
// itself instead of unwinding the run and losing the execution record.
func contain(
	ctx context.Context,
	call nodeCall,
	body func() (nodes.NodeResult, *perItemRecord, *nodeFailure),
) (res nodes.NodeResult, perItem *perItemRecord, failure *nodeFailure) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		logging.InfraEvent(
			ctx, slog.LevelError, "workflow.executor.node_panic_recovered",
			slog.String("workflow_id", call.run.WorkflowID),
			slog.String("execution_id", call.run.ExecutionID),
			slog.String("node_id", call.node.ID),
			slog.String("node_type", call.node.Type),
			slog.String("panic", fmt.Sprintf("%v", r)),
			slog.String("stack", string(debug.Stack())),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindFatal)),
			slog.String(logging.FieldFailureLocation, "workflow.Executor.runNode"),
		)
		res, perItem = nodes.NodeResult{}, nil
		failure = &nodeFailure{code: wftypes.NodeErrPanicked, message: fmt.Sprintf("node panicked: %v", r)}
	}()
	return body()
}

// interruption replaces a node's own error with the real cause when the node
// failed because its time ran out or the run was stopped around it. A node
// that failed for its own reasons keeps its error.
func interruption(runCtx, nodeCtx context.Context, budget, runLimit time.Duration, failure *nodeFailure) *nodeFailure {
	switch {
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		return &nodeFailure{
			code:    wftypes.NodeErrRunTimeout,
			message: runTimeoutMessage(runLimit),
			params:  map[string]any{"timeoutMs": runLimit.Milliseconds()},
		}
	case runCtx.Err() != nil:
		return &nodeFailure{code: wftypes.NodeErrRunCancelled, message: "the run was cancelled while this step was running"}
	case errors.Is(nodeCtx.Err(), context.DeadlineExceeded):
		return &nodeFailure{
			code:    wftypes.NodeErrTimeout,
			message: fmt.Sprintf("the step timed out after %s", budget),
			params:  map[string]any{"timeoutMs": budget.Milliseconds()},
		}
	default:
		return failure
	}
}

func runTimeoutMessage(limit time.Duration) string {
	if limit <= 0 {
		return "the run timed out"
	}
	return fmt.Sprintf("the run timed out after %s", limit)
}

// ExecuteNodeRequest is the input for single-node execution.
type ExecuteNodeRequest struct {
	NodeID string
	// Inputs, when set, replace the node's configured inputs (the values a
	// user edited in a test step); their templates are resolved like the
	// node's own. Edges are not consulted.
	Inputs          map[string]any
	UpstreamOutputs map[string]map[string]any
	UsePin          bool
	// Env overrides the executor's default environment (company secrets and
	// plugin context variables come from the caller's scope).
	Env *nodes.Env
}

// ExecuteNode runs a single node of wf against caller-supplied upstream
// outputs, with the same node runner a full run uses. A node whose configured
// credential is not available is not run: the call answers with that error
// instead of a node record.
func (e *Executor) ExecuteNode(ctx context.Context, wf *wftypes.Workflow, req ExecuteNodeRequest) (*wftypes.NodeExecution, error) {
	if wf == nil {
		return nil, apperr.BadRequest("workflow is required")
	}
	if req.NodeID == "" {
		return nil, apperr.BadRequest("nodeId is required")
	}
	graph := newGraphIndex(wf.Nodes, wf.Edges, e.registry)
	node, found := graph.nodes[req.NodeID]
	if !found {
		return nil, apperr.NotFound("workflow node", req.NodeID)
	}

	outputs := req.UpstreamOutputs
	if req.UsePin {
		var err error
		if outputs, err = mergePinnedUpstreamOutputs(wf, req.NodeID, outputs); err != nil {
			return nil, err
		}
	}
	if outputs == nil {
		outputs = map[string]map[string]any{}
	}
	env := e.env
	if req.Env != nil {
		env = *req.Env
	}

	call := nodeCall{
		node:    node,
		inbound: graph.inbound[node.ID],
		outputs: outputs,
		scope: newLazyScope(func() expressions.EvalContext {
			meta := runMeta(wftypes.RunIdentity{
				WorkflowID: wf.ID, WorkflowName: wf.Name, WorkflowActive: wf.Enabled, Mode: wftypes.ExecutionModeTest,
			})
			return graph.evalContext(node.ID, outputs, false, env, meta)
		}),
		env: env,
	}
	if req.Inputs != nil {
		call.inputs = &inputBindings{parameters: req.Inputs}
	}
	outcome := e.runNode(ctx, call)
	return &outcome.execution, nil
}
