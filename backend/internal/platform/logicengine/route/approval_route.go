package route

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

// EvaluateApprovalRoute resolves approver roles from the approval.route rule
// for the record entityType/entityID by starting the rule's process run. The
// run evaluates the rule once: a run that finishes names the approvers in its
// output; a run that stops at its wait step names them in the context it
// paused with, and the result names that step (Process): the caller creates
// the approval request the run waits for, and that request's decision resumes
// it (DeliverApprovalDecision). Inside a transaction the run exists only if
// the caller commits. The rule's decision is recorded on the collector of ctx
// (logicinvoke.WithDecisions), as any rule evaluation is.
//
// Without a process runner (unit tests) the rule is evaluated as a table.
func EvaluateApprovalRoute(
	ctx context.Context,
	entityType, entityID string,
	amount float64,
	requesterRole string,
) ApprovalRouteResult {
	input := approvalRouteInput(entityType, entityID, amount, requesterRole)
	start := time.Now()
	if !process.Available() {
		return evaluateApprovalRouteTable(ctx, entityType, input, start)
	}
	fallback := defaultApprovalRoute(ctx, entityType)
	run, err := process.Start(ctx, ApprovalRouteLogicKey, input, "")
	if err != nil {
		// A genuine process-run failure must not be silently folded into the
		// "no published logic" fallback. Surface it so callers can decide.
		logRouteOutcome(ctx, ApprovalRouteLogicKey, entityType, false, true, err.Error(), start)
		fallback.EngineFailed = true
		return fallback
	}
	var decided map[string]any
	switch {
	case run == nil:
	case run.Status == "success" && len(run.Output) > 0:
		decided = run.Output
	case run.Status == "waiting":
		fallback.Process = &ApprovalProcess{RunID: run.ID, WaitNodeID: run.WaitNodeID, SignalName: run.WaitSignalName}
		decided = run.WaitContext
	case run.Error != "":
		logRouteOutcome(ctx, ApprovalRouteLogicKey, entityType, false, true, run.Error, start)
		fallback.EngineFailed = true
		return fallback
	}
	if len(decided) == 0 {
		// The rule answered nothing: the run has no published graph, or its
		// wait step reports no context. The default approvers decide.
		logRouteOutcome(ctx, ApprovalRouteLogicKey, entityType, false, true, "no_published_logic", start)
		fallback.EngineFailed = true
		return fallback
	}
	out := mapApprovalRouteOutput(ctx, entityType, decided)
	out.Process = fallback.Process
	if run != nil {
		logicinvoke.RecordDecision(ctx, ApprovalRouteLogicKey, logicinvoke.Source(run.Source), run.Revision, decided)
	}
	logRouteOutcome(ctx, ApprovalRouteLogicKey, entityType, true, false, "", start)
	return out
}

// PreviewApprovalRoute resolves the approvers a submission of the record would
// wait for, without starting a process run: the rule is evaluated as a table.
// It serves previews (the "approve" action of a purchase order asking whether
// the caller may approve alone); a submission uses EvaluateApprovalRoute.
func PreviewApprovalRoute(
	ctx context.Context,
	entityType, entityID string,
	amount float64,
	requesterRole string,
) ApprovalRouteResult {
	return evaluateApprovalRouteTable(runner.OnlyAsking(ctx), entityType, approvalRouteInput(entityType, entityID, amount, requesterRole), time.Now())
}

func approvalRouteInput(entityType, entityID string, amount float64, requesterRole string) map[string]any {
	return map[string]any{
		"entity_type":    entityType,
		"entity_id":      entityID,
		"amount":         amount,
		"requester_role": requesterRole,
		"auto_approve":   false,
	}
}

// evaluateApprovalRouteTable evaluates the rule's table (a published graph
// stops at its wait step and answers what it decided before it) without a run.
func evaluateApprovalRouteTable(ctx context.Context, entityType string, input map[string]any, start time.Time) ApprovalRouteResult {
	fallback := defaultApprovalRoute(ctx, entityType)
	r := logicinvoke.Resolve(ctx, ApprovalRouteLogicKey, input, logicinvoke.Options{RequireFeatureFlag: true})
	if !r.UsedLogic || r.Error != "" || len(r.Output) == 0 {
		if r.Error != "" {
			// Hard evaluation error: distinct from a clean miss.
			logRouteOutcome(ctx, ApprovalRouteLogicKey, entityType, false, true, r.Error, start)
			fallback.EngineFailed = true
			return fallback
		}
		// No published logic found: the result still routes to the default
		// approvers (defaultApprovalRoute) and says the engine did not answer.
		logRouteOutcome(ctx, ApprovalRouteLogicKey, entityType, false, true, "no_published_logic", start)
		fallback.EngineFailed = true
		return fallback
	}
	out := mapApprovalRouteOutput(ctx, entityType, r.Output)
	logRouteOutcome(ctx, ApprovalRouteLogicKey, entityType, true, false, "", start)
	return out
}
