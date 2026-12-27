package logic

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// runProcessNode resolves a node's inputs and executes it with the guarantees
// the automation executor gives: the node is bounded by the executor's time
// budget for it, a panic becomes a node error instead of unwinding the worker
// and leaving the run to be reclaimed and crash again, and its outputs are
// what a stored run gives back. outputOrder names the nodes before this one in
// the order the run goes through them: a template that reads a field several
// of them emitted gets the latest one's. warnings name the fields the node's
// templates read that were not there.
func (s *Service) runProcessNode(
	ctx context.Context, rec *ProcessRunRecord, node wftypes.Node, edges []wftypes.Edge, outputOrder []string, env nodes.Env,
) (res nodes.NodeResult, warnings []wftypes.NodeWarning, err error) {
	defer func() {
		if r := recover(); r != nil {
			res, err = nodes.NodeResult{}, fmt.Errorf("node %q panicked: %v", node.ID, r)
			logging.InfraEvent(
				ctx, slog.LevelError, "workflow.logic.process.node_panic_recovered",
				slog.String("run_id", rec.ID),
				slog.String("logic_key", rec.LogicKey),
				slog.String("node_id", node.ID),
				slog.String("node_type", node.Type),
				slog.String("panic", fmt.Sprintf("%v", r)),
				slog.String("stack", string(debug.Stack())),
				slog.String(logging.FieldErrorKind, string(logging.ErrorKindFatal)),
				slog.String(logging.FieldFailureLocation, "workflow.logic.process.runProcessNode"),
			)
		}
	}()

	// Templates read the run's identity: a process run only ever starts on
	// the published graph of its logic key.
	inputs, warnings, err := wfexec.ResolveInputs(node, edges, rec.NodeOutputs, outputOrder, env, wftypes.RunIdentity{
		WorkflowID: rec.Checkpoint.WorkflowID, WorkflowName: rec.LogicKey, WorkflowActive: true, ExecutionID: rec.ID,
	})
	if err != nil {
		return nodes.NodeResult{}, warnings, err
	}
	instance, ok := nodes.Default.Create(node.Type)
	if !ok {
		return nodes.NodeResult{}, warnings, fmt.Errorf("unknown node type %q", node.Type)
	}
	timeout, err := processNodeBudget(node, instance, inputs)
	if err != nil {
		return nodes.NodeResult{}, warnings, err
	}
	nodeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	res, err = instance.Execute(nodes.NodeContext{
		Inputs:   inputs,
		Env:      env,
		Ctx:      nodeCtx,
		Outputs:  wfexec.ToNodeParams(node.Outputs),
		Metadata: node.Metadata,
	})
	if err != nil || res.Error != "" {
		// Only the node's own deadline is a timeout; a cancelled parent means
		// the worker is shutting down or lost its claim.
		if errors.Is(nodeCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return nodes.NodeResult{}, warnings, fmt.Errorf("node %q timed out after %s", node.ID, timeout)
		}
		return res, warnings, err
	}
	// The steps after this one, and the worker that resumes the run from its
	// checkpoint, must read the same values: plain JSON, whatever Go types the
	// node built its result from. A value JSON has no form for fails the step
	// here; stored, it would make every later checkpoint of the run unwritable.
	if res.Outputs, err = wfexec.StorableOutputs(res.Outputs); err != nil {
		return nodes.NodeResult{}, warnings, err
	}
	return res, warnings, nil
}

// processNodeBudget is the time one node of a process run may take, under the
// run policy the automation executor applies: the node's own timeoutMs setting
// when it has one, the policy default otherwise, and for a node that waits on
// purpose (a delay) its planned wait plus the policy margin, so a delay longer
// than the default node timeout is not cut off. A setting or a wait the policy
// does not allow fails the node, as it does in an automation run.
func processNodeBudget(node wftypes.Node, instance nodes.ExecutableNode, inputs map[string]any) (time.Duration, error) {
	policy := wftypes.DefaultRunPolicy()
	settings, err := wfexec.ParseNodeSettings(node.Metadata, policy)
	if err != nil {
		return 0, err
	}
	var planned time.Duration
	if waiter, waits := instance.(wfexec.PlannedWaiter); waits {
		if planned, err = waiter.PlannedWait(inputs); err != nil {
			return 0, err
		}
	}
	return policy.NodeBudget(settings.Timeout, planned), nil
}

// executeProcessNodeWithHeartbeat runs execute while refreshing the run's
// lease every interval. The third result is non-nil when the lease could not
// be kept (the claim was lost or the caller's context ended): the node context
// is cancelled and the caller must stop without writing run state.
//
// A run advanced inside the caller's transaction holds no lease to refresh:
// nobody else can claim it before that transaction ends, and the transaction
// must not be used from a second goroutine while the node reads through it.
func (s *Service) executeProcessNodeWithHeartbeat(
	ctx context.Context, rec *ProcessRunRecord, interval time.Duration,
	execute func(context.Context) (nodes.NodeResult, error),
) (nodes.NodeResult, error, error) {
	if inCallerTx(ctx) {
		result, runErr := execute(ctx)
		if err := ctx.Err(); err != nil {
			return nodes.NodeResult{}, nil, err
		}
		return result, runErr, nil
	}
	nodeCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := make(chan struct{})
	finished := make(chan error, 1)
	safe.Go(nodeCtx, "erp.workflow.process_node.heartbeat", func(nodeCtx context.Context) {
		sent := false
		defer func() {
			if !sent {
				finished <- fmt.Errorf("process run %s heartbeat panicked", rec.ID)
			}
		}()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				sent = true
				finished <- nil
				return
			case <-nodeCtx.Done():
				sent = true
				finished <- nodeCtx.Err()
				return
			case <-ticker.C:
				previous := rec.UpdatedAt
				next := leaseNow()
				if !next.After(previous) {
					next = previous.Add(time.Microsecond)
				}
				owned, err := s.repo.HeartbeatLogicProcessRun(nodeCtx, rec.ID, previous, next)
				if err != nil || !owned {
					cancel()
					if err == nil {
						err = fmt.Errorf("process run %s claim lost", rec.ID)
					}
					sent = true
					finished <- err
					return
				}
				rec.UpdatedAt = next
			}
		}
	})
	result, runErr := execute(nodeCtx)
	close(stop)
	if err := <-finished; err != nil {
		return nodes.NodeResult{}, nil, err
	}
	return result, runErr, nil
}
