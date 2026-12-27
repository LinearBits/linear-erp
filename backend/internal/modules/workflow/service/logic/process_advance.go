package logic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	workflowlifecycle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/lifecycle"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Trace step status values of a process run.
const (
	processStepCompleted = "completed"
	processStepError     = "error"
	processStepWaiting   = "waiting"
)

const (
	// waitSignalNodeType is the only node type allowed to pause a run. It
	// pauses with the outputs of the nodes.ProcessPause* contract.
	waitSignalNodeType = "logic-wait-signal"

	// maxProcessRunReclaims bounds how often a run may be reclaimed from a
	// stale lease without completing a node in between. A run that keeps
	// taking its worker down is failed instead of being retried forever.
	maxProcessRunReclaims = 3
)

// AdvanceLogicProcessRun executes a run from its checkpoint until it finishes,
// fails or reaches a wait node. It is a no-op for a run this caller may not
// take: a finished run, a run another worker holds a fresh lease on, and a
// waiting run, which only SignalLogicProcess can release. A waiting run whose
// wait deadline has passed is failed instead of advanced.
func (s *Service) AdvanceLogicProcessRun(ctx context.Context, runID string) (*LogicProcessRun, error) {
	rec, claimed, err := s.claimProcessRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return logicProcessRunFromRecord(rec), nil
	}
	return s.runClaimedProcess(ctx, rec)
}

// claimProcessRun takes ownership of a runnable run. The row is locked
// (SELECT … FOR UPDATE), marked running and committed before any node
// executes, so the row lock is never held across node execution and a racing
// caller sees a fresh lease and backs off. Inside a caller's transaction the
// claim is part of it instead: the run stays locked, and invisible to other
// workers, until the caller commits what the advance wrote.
func (s *Service) claimProcessRun(ctx context.Context, runID string) (rec *ProcessRunRecord, claimed bool, err error) {
	// abandoned and timedOut mark a run the claim itself finished.
	abandoned, timedOut := false, false
	err = s.withRunTx(ctx, func(txCtx context.Context) error {
		claimed, abandoned, timedOut = false, false, false
		locked, lockErr := s.lockProcessRun(txCtx, runID, "AdvanceLogicProcessRun")
		if lockErr != nil {
			return lockErr
		}
		rec = locked
		if timedOut = waitExpired(locked, time.Now()); timedOut {
			return s.expireProcessWait(txCtx, locked)
		}
		if !processRunClaimable(locked) {
			return nil
		}
		if isStaleRunning(locked) {
			locked.Checkpoint.Reclaims++
			abandoned = locked.Checkpoint.Reclaims > maxProcessRunReclaims
			logging.InfraEvent(
				txCtx, slog.LevelWarn, "workflow.logic.process.stale_running_reclaimed",
				slog.String("run_id", runID),
				slog.Time("updated_at", locked.UpdatedAt),
				slog.Int("reclaims", locked.Checkpoint.Reclaims),
				slog.Bool("abandoned", abandoned),
				slog.String(logging.FieldFailureLocation, "workflow.logic.process.AdvanceLogicProcessRun"),
			)
		}
		if abandoned {
			failProcessRun(locked, fmt.Sprintf("process run abandoned: its worker was interrupted %d times without completing a step", locked.Checkpoint.Reclaims))
			locked.UpdatedAt = time.Now()
		} else {
			locked.Status = logicProcessStatusRunning
			locked.UpdatedAt = leaseNow()
		}
		if updateErr := s.repo.UpdateLogicProcessRun(txCtx, locked); updateErr != nil {
			return logging.LogInfraErrorAndReturn(txCtx, "workflow.logic.process.advance_lock_update_failed", "workflow.logic.process.AdvanceLogicProcessRun", "update_run", updateErr)
		}
		claimed = !abandoned
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	if abandoned || timedOut {
		s.recordProcessExecution(ctx, rec)
	}
	return rec, claimed, nil
}

// processRunClaimable reports whether an advance may take the run. A waiting
// run never is: only its signal moves it back to pending, so a duplicate or
// recovery job cannot carry a run past an approval step. (A wait that timed
// out is failed by the claim before this is asked.)
func processRunClaimable(rec *ProcessRunRecord) bool {
	switch rec.Status {
	case logicProcessStatusPending:
		return true
	case logicProcessStatusRunning:
		return isStaleRunning(rec)
	default:
		return false
	}
}

// runClaimedProcess walks the run's pinned graph from its checkpoint. Nodes
// that already have an output or were skipped are not visited again, so the
// run resumes by node identity, not by position.
func (s *Service) runClaimedProcess(ctx context.Context, rec *ProcessRunRecord) (*LogicProcessRun, error) {
	ordered, edges, err := s.processRunGraph(rec)
	if err != nil {
		failProcessRun(rec, err.Error())
		return s.finishProcessRun(ctx, rec)
	}
	skipped := make(map[string]bool, len(rec.Checkpoint.Skipped))
	for _, nodeID := range rec.Checkpoint.Skipped {
		skipped[nodeID] = true
	}
	steps := restoreTraceSteps(rec.Trace)
	env := withPinnedTables(s.hooks.EnvForContext(ctx), rec.Checkpoint)
	// order names the nodes in the order the walk goes through them; the part
	// before a node is the order its templates read the earlier outputs in.
	order := make([]string, len(ordered))
	for i, node := range ordered {
		order[i] = node.ID
	}

	// decided is what the rule had answered when the run began to wait.
	var decided map[string]any
walk:
	for i, node := range ordered {
		nodeID := node.ID
		if _, done := rec.NodeOutputs[nodeID]; done || skipped[nodeID] {
			continue
		}
		rec.StepIndex = i
		// A failed node fails the whole run, so no source is ever "failed" here.
		if wfexec.ShouldSkip(node, edges, rec.NodeOutputs, nil, skipped) {
			skipped[nodeID] = true
			rec.Checkpoint.Skipped = append(rec.Checkpoint.Skipped, nodeID)
			rec.StepIndex = i + 1
			continue
		}

		step := map[string]any{"node_id": nodeID, "type": node.Type, "title": workflowlifecycle.StepTitle(rec.LogicKey, node.Type, node.Name)}
		steps = append(steps, step)
		var warnings []wftypes.NodeWarning
		res, runErr, claimErr := s.executeProcessNodeWithHeartbeat(ctx, rec, wftypes.ProcessRunStaleLease/3,
			func(nodeCtx context.Context) (result nodes.NodeResult, err error) {
				result, warnings, err = s.runProcessNode(nodeCtx, rec, node, edges, order[:i], env)
				return result, err
			})
		if claimErr != nil {
			return nil, claimErr
		}
		if len(warnings) > 0 {
			// As the trace reads back from JSON, under the field names a run
			// record gives its warnings.
			step["warnings"] = nodes.NormalizeValue(warnings)
		}
		var pause *processPause
		if runErr == nil && res.Error == "" {
			pause, runErr = readProcessPause(node, res)
		}
		if runErr != nil {
			res.Error = runErr.Error()
		}
		if res.Error != "" {
			failProcessRun(rec, res.Error)
			step["status"] = processStepError
			step["error"] = rec.Error
			break walk
		}
		if pause != nil {
			rec.Status = logicProcessStatusWaiting
			rec.WaitNodeID = nodeID
			rec.WaitSignalName = pause.signalName
			rec.Checkpoint.WaitContext = pause.context
			if !rec.Checkpoint.DecisionKept {
				decided = s.decidedSoFar(ctx, rec, ordered)
				rec.Checkpoint.DecisionKept = decided != nil
			}
			rec.Checkpoint.WaitDeadline = waitDeadline(time.Now(), pause.timeout)
			step["status"] = processStepWaiting
			break walk
		}

		if changed := StepChanges(node.Type, handedTo(nodeID, edges, rec.NodeOutputs), res.Outputs); len(changed) > 0 {
			step["changed"] = changed
		}
		rec.NodeOutputs[nodeID] = res.Outputs
		if node.Type == "decision-table" {
			rec.Checkpoint.DecisionKept = false
		}
		rec.StepIndex = i + 1
		rec.Checkpoint.Reclaims = 0
		step["status"] = processStepCompleted
		steps[len(steps)-1] = ScrubExecutionTrace(step)
		// Checkpoint after every node: a crash or a reclaim resumes after the
		// completed (possibly side-effecting) nodes instead of re-running them,
		// and the refreshed updated_at keeps the lease from going stale.
		completed := wftypes.ProcessRunStep{NodeID: nodeID, Outputs: res.Outputs, Trace: steps[len(steps)-1]}
		if err := s.checkpointProcessRun(ctx, rec, steps, completed); err != nil {
			return nil, err
		}
	}

	rec.Trace = processTrace(rec.Checkpoint, steps)
	if path := processDecisionPath(ordered, rec.NodeOutputs); len(path) > 0 {
		rec.Trace["decision_path"] = path
	}
	if rec.Status == logicProcessStatusRunning {
		s.completeProcessRun(ctx, rec, ordered)
	}
	run, err := s.finishProcessRun(ctx, rec)
	if err == nil && decided != nil {
		s.recordProcessDecision(ctx, rec, logicStatusOK, decided)
	}
	return run, err
}

// decidedSoFar is the rule's answer from the steps a run has taken, nil when
// none of them decided.
func (s *Service) decidedSoFar(ctx context.Context, rec *ProcessRunRecord, executed []wftypes.Node) map[string]any {
	found, _ := extractGraphOutputsFromNodeOutputs(executed, rec.NodeOutputs)
	if found == nil {
		return nil
	}
	answer, err := s.MapLogicOutput(ctx, rec.LogicKey, rec.Input, found)
	if err != nil {
		return nil
	}
	return answer
}

// processRunGraph builds the executable graph of a run from the graph pinned
// on it when it started: its nodes in topological order, which is the order
// the walk executes them in, and its edges. The pinned nodes are copied first
// because preparing them for execution rewrites their inputs and metadata,
// which must not leak back into the checkpoint.
func (s *Service) processRunGraph(rec *ProcessRunRecord) ([]wftypes.Node, []wftypes.Edge, error) {
	pinned := rec.Checkpoint
	if len(pinned.Nodes) == 0 {
		return nil, nil, errors.New("no published process graph available")
	}
	graphNodes := make([]wftypes.Node, len(pinned.Nodes))
	for i, n := range pinned.Nodes {
		metadata := make(map[string]string, len(n.Metadata))
		for k, v := range n.Metadata {
			metadata[k] = v
		}
		n.Metadata = metadata
		graphNodes[i] = n
	}
	wf := &wftypes.Workflow{ID: pinned.WorkflowID, Name: rec.LogicKey, Nodes: graphNodes, Edges: pinned.Edges}
	s.hooks.PrepareLogicGraphExecution(wf, rec.LogicKey, rec.Input)
	order, err := wftypes.TopoSort(wf.Nodes, wf.Edges)
	if err != nil {
		return nil, nil, err
	}
	nodeByID := make(map[string]wftypes.Node, len(wf.Nodes))
	for _, n := range wf.Nodes {
		nodeByID[n.ID] = n
	}
	ordered := make([]wftypes.Node, len(order))
	for i, nodeID := range order {
		ordered[i] = nodeByID[nodeID]
	}
	return ordered, wf.Edges, nil
}

// processPause is what a wait node asks for when it pauses a run: the signal
// that resumes the run, the context the node holds until then and how long
// the run may wait (zero: without limit).
type processPause struct {
	signalName string
	context    map[string]any
	timeout    time.Duration
}

// readProcessPause reports whether the result of a node pauses the run (nil
// when it does not). Only a wait node can pause, and its pause must name the
// signal that resumes it: a signal request names what it answers, so a pause
// without a name could never be resumed and is an error instead of a wait.
func readProcessPause(node wftypes.Node, res nodes.NodeResult) (*processPause, error) {
	if node.Type != waitSignalNodeType {
		return nil, nil
	}
	if paused, _ := res.Outputs[nodes.ProcessPauseOutput].(bool); !paused {
		return nil, nil
	}
	signalName, _ := res.Outputs[nodes.ProcessPauseSignalOutput].(string)
	signalName = strings.TrimSpace(signalName)
	if signalName == "" {
		return nil, fmt.Errorf("wait node %q paused without naming its signal", node.ID)
	}
	timeout, err := readPauseTimeout(node, res)
	if err != nil {
		return nil, err
	}
	waitContext, _ := res.Outputs[nodes.ProcessPauseContextOutput].(map[string]any)
	return &processPause{signalName: signalName, context: waitContext, timeout: timeout}, nil
}

// completeProcessRun derives the run's output once every node has settled.
// executed lists the run's nodes in the order the walk went through them.
func (s *Service) completeProcessRun(ctx context.Context, rec *ProcessRunRecord, executed []wftypes.Node) {
	zenOut, logicOut := extractGraphOutputsFromNodeOutputs(executed, rec.NodeOutputs)
	output := logicOut
	if output == nil && zenOut != nil {
		mapped, err := s.MapLogicOutput(ctx, rec.LogicKey, rec.Input, zenOut)
		if err != nil {
			failProcessRun(rec, err.Error())
			return
		}
		output = mapped
	}
	if output == nil {
		failProcessRun(rec, "process produced no output")
		return
	}
	if err := s.hooks.ValidateLogicOutput(rec.LogicKey, output); err != nil {
		failProcessRun(rec, err.Error())
		return
	}
	now := time.Now()
	rec.Status = logicProcessStatusCompleted
	rec.Output = output
	rec.CompletedAt = &now
}

// failProcessRun marks a run failed. The message is redacted: it is stored,
// returned to API clients and shown in run history.
func failProcessRun(rec *ProcessRunRecord, message string) {
	now := time.Now()
	rec.Status = logicProcessStatusFailed
	rec.Error = redact.String(message)
	rec.CompletedAt = &now
}

// finishProcessRun writes the state the walk ended in (success, error or
// waiting) while this worker still owns the run, and records finished runs in
// the logic execution history. A failed write is surfaced: the run stays
// running until its lease goes stale and is then reclaimed.
func (s *Service) finishProcessRun(ctx context.Context, rec *ProcessRunRecord) (*LogicProcessRun, error) {
	rec.Trace = ScrubExecutionTrace(rec.Trace)
	expectedUpdatedAt := rec.UpdatedAt
	rec.UpdatedAt = time.Now()
	saved, err := s.repo.UpdateClaimedLogicProcessRun(ctx, rec, expectedUpdatedAt)
	if err == nil && !saved {
		err = fmt.Errorf("process run %s claim lost", rec.ID)
	}
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "workflow.logic.process.persist_run_state_failed",
			logging.ErrorAttr(err),
			slog.String("logic_key", rec.LogicKey),
			slog.String("run_id", rec.ID),
			slog.String("status", rec.Status),
			slog.String(logging.FieldFailureLocation, "workflow.logic.process.finishProcessRun"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
		)
		return nil, fmt.Errorf("persist process run %s state %q: %w", rec.ID, rec.Status, err)
	}
	if rec.Status != logicProcessStatusWaiting {
		s.recordProcessExecution(ctx, rec)
	}
	return logicProcessRunFromRecord(rec), nil
}

// recordProcessExecution keeps how a run ended among the rule's decisions. One
// that ended well after a wait decided before it, and is there already.
func (s *Service) recordProcessExecution(ctx context.Context, rec *ProcessRunRecord) {
	if rec.Checkpoint.DecisionKept && rec.Status == logicProcessStatusCompleted {
		return
	}
	s.recordProcessDecision(ctx, rec, rec.Status, rec.Output)
}

func (s *Service) recordProcessDecision(ctx context.Context, rec *ProcessRunRecord, status string, output map[string]any) {
	about := recordOf(ctx, s.hooks.CatalogEntryByKey(rec.LogicKey), rec.Checkpoint.Tier, RecordRef{}, rec.Input)
	s.recordLogicExecution(ctx, &LogicExecution{
		LogicKey: rec.LogicKey, WorkflowID: rec.Checkpoint.WorkflowID,
		EntityType: about.Entity, EntityID: about.ID,
		Status: status, Error: rec.Error, AskedBy: &wftypes.AskedBy{UserID: rec.StartedBy},
	}, rec.Input, output, rec.Trace)
}

// leaseNow is the updated_at a worker writes when it claims or heartbeats a
// run, truncated to the database's microsecond precision so it can be matched
// exactly by the fenced checkpoint.
func leaseNow() time.Time {
	return time.Now().Truncate(time.Microsecond)
}

// checkpointProcessRun persists the step just completed while this worker
// still owns the run; the store writes that step, not the whole run. Every
// step in steps is already scrubbed. An error means the write failed or
// another worker has reclaimed the run; either way the caller must stop
// without writing further state.
func (s *Service) checkpointProcessRun(ctx context.Context, rec *ProcessRunRecord, steps []map[string]any, completed wftypes.ProcessRunStep) error {
	prev := rec.UpdatedAt
	rec.Trace = processTrace(rec.Checkpoint, steps)
	rec.UpdatedAt = leaseNow()
	if !rec.UpdatedAt.After(prev) {
		rec.UpdatedAt = prev.Add(time.Microsecond)
	}
	owned, err := s.repo.CheckpointLogicProcessRun(ctx, rec, prev, completed)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.logic.process.checkpoint_failed",
			logging.ErrorAttr(err),
			slog.String("run_id", rec.ID),
			slog.String(logging.FieldFailureLocation, "workflow.logic.process.checkpointProcessRun"),
		)
		rec.UpdatedAt = prev
		return fmt.Errorf("persist process run checkpoint: %w", err)
	}
	if !owned {
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.logic.process.lost_claim",
			slog.String("run_id", rec.ID),
			slog.String(logging.FieldFailureLocation, "workflow.logic.process.checkpointProcessRun"),
		)
		return fmt.Errorf("process run %s claim lost", rec.ID)
	}
	return nil
}

// processTrace builds the visible trace of a run: what the run started on,
// under the keys a rule evaluation records it with, and the steps it has
// taken. Steps are stored as []any, the shape they have when read back from
// JSON and the one the trace scrubber walks.
func processTrace(pinned wftypes.ProcessRunCheckpoint, steps []map[string]any) map[string]any {
	trace := map[string]any{"mode": "process"}
	if pinned.Tier != "" {
		trace["source"] = pinned.Tier
	}
	if pinned.RevisionID != "" {
		trace["revision_id"] = pinned.RevisionID
	}
	if len(steps) > 0 {
		items := make([]any, len(steps))
		for i, step := range steps {
			items[i] = step
		}
		trace["steps"] = items
	}
	return trace
}

// restoreTraceSteps returns the steps recorded in a run's trace.
func restoreTraceSteps(trace map[string]any) []map[string]any {
	raw, _ := trace["steps"].([]any)
	steps := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if step, ok := item.(map[string]any); ok {
			steps = append(steps, step)
		}
	}
	return steps
}

// extractGraphOutputsFromNodeOutputs picks the run's result from its node
// outputs. executed lists the nodes in the order they ran, which is how the
// hybrid runner reads them too: with several decision tables the one that ran
// last wins, wherever the canvas happened to save it.
func extractGraphOutputsFromNodeOutputs(executed []wftypes.Node, outputs map[string]map[string]any) (zenOut, logicOut map[string]any) {
	for _, n := range executed {
		out, ok := outputs[n.ID]
		if !ok {
			continue
		}
		switch n.Type {
		case "logic-output":
			if r, ok := out["result"].(map[string]any); ok {
				logicOut = r
			}
		case "decision-table":
			if o, ok := out["output"].(map[string]any); ok {
				zenOut = o
			}
			if c, ok := out["context"].(map[string]any); ok {
				zenOut = c
			}
		}
	}
	return zenOut, logicOut
}

func logicProcessRunFromRecord(rec *ProcessRunRecord) *LogicProcessRun {
	inJSON, _ := json.Marshal(rec.Input)
	outJSON, _ := json.Marshal(rec.Output)
	traceJSON, _ := json.Marshal(rec.Trace)
	var deadline *time.Time
	var waitContext map[string]any
	if rec.Status == logicProcessStatusWaiting {
		deadline = rec.Checkpoint.WaitDeadline
		waitContext = rec.Checkpoint.WaitContext
	}
	return &LogicProcessRun{
		ID:             rec.ID,
		LogicKey:       rec.LogicKey,
		Status:         rec.Status,
		IdempotencyKey: rec.IdempotencyKey,
		Input:          inJSON,
		Output:         outJSON,
		Error:          rec.Error,
		Trace:          traceJSON,
		WaitNodeID:     rec.WaitNodeID,
		WaitSignalName: rec.WaitSignalName,
		WaitContext:    waitContext,
		WaitDeadline:   deadline,
		Tier:           rec.Checkpoint.Tier,
		RevisionNumber: rec.Checkpoint.RevisionNumber,
		StepIndex:      rec.StepIndex,
		StartedBy:      rec.StartedBy,
		CreatedAt:      rec.CreatedAt,
		UpdatedAt:      rec.UpdatedAt,
		CompletedAt:    rec.CompletedAt,
	}
}
