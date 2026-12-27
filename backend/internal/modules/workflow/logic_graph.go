package workflow

import (
	"context"
	"errors"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const logicModeHybrid = "hybrid"

var errLogicGraphNoOutput = errors.New("logic graph produced no output")

// executeLogicGraph runs the graph of a resolved logic source. Its
// decision-table nodes load the tables the source resolved for them.
func (s *Service) executeLogicGraph(
	ctx context.Context,
	logicKey string,
	src *logicsvc.Source,
	input map[string]any,
) *SimulateLogicResponse {
	wf := &wftypes.Workflow{
		ID:    src.WorkflowID,
		Name:  logicKey,
		Nodes: src.Graph.Nodes,
		Edges: src.Graph.Edges,
	}
	if scope := tenant.FromContext(ctx); scope.TenantID != "" {
		wf.TenantID = scope.TenantID
		wf.CompanyID = scope.CompanyID
	}
	prepareLogicGraphExecution(wf, logicKey, input)

	start := time.Now()
	exec, err := s.exec.ExecuteWithEnv(ctx, wf, s.logicEvaluationEnv(ctx, src))
	resp := &SimulateLogicResponse{Trace: map[string]any{
		"mode":        logicModeHybrid,
		"workflow_id": src.WorkflowID,
		"duration_ms": int(time.Since(start).Milliseconds()),
		"graph_steps": nodeExecutionTrace(logicKey, exec),
	}}
	if path := logicsvc.GraphDecisionPath(src.Graph, exec); len(path) > 0 {
		resp.Trace["decision_path"] = path
	}

	switch {
	case err != nil:
		resp.Error = logicsvc.EvaluationError(err)
		return resp
	// A graph that stopped at a wait step has been evaluated: its answer is
	// what it decided before the wait, which only a process run goes on to do.
	case exec == nil || exec.Status == wftypes.StatusError && !exec.StoppedAtWait():
		resp.Error = "logic graph execution failed"
		if exec != nil && exec.Error != "" {
			resp.Error = exec.Error
		}
		return resp
	}

	output, err := s.logicGraphOutput(ctx, logicKey, input, exec)
	if err != nil {
		resp.Error = logicsvc.EvaluationError(err)
		return resp
	}
	resp.Output = output
	if err := s.ValidateLogicOutput(logicKey, output); err != nil {
		resp.Error = err.Error()
	}
	return resp
}

// logicGraphTables is the decision-table loader of logic-graph runs. Their
// nodes carry the table references the logic source resolved for them.
type logicGraphTables struct {
	logic *logicsvc.Service
}

func (t logicGraphTables) DecisionTableJDM(ctx context.Context, ref string) ([]byte, error) {
	return t.logic.GraphTableJDM(ctx, ref)
}

// logicGraphEnv is the node environment of logic-graph runs: the workflow
// environment with the loader that understands resolved table references.
// Automation workflows never get it, and no run reads tables through it as it
// is: an evaluation narrows it to the tables of its source
// (logicEvaluationEnv), a process run to the tables it started on.
func (s *Service) logicGraphEnv(ctx context.Context) nodes.Env {
	env := s.EnvForContext(ctx)
	env.DecisionTables = logicGraphTables{logic: s.logic}
	// A rule never decides another rule or executes custom edge JS: it stays
	// deterministic and cannot recurse forever.
	env.Rules = nil
	env.EdgeFunctions = nil
	return env
}

// logicEvaluationEnv is the node environment of one evaluation of src. Its
// decision-table nodes, and anything else that asks for a table while the
// graph runs, are served the tables src resolved and no other.
func (s *Service) logicEvaluationEnv(ctx context.Context, src *logicsvc.Source) nodes.Env {
	env := s.logicGraphEnv(ctx)
	env.DecisionTables = s.logic.BoundTables(src)
	return env
}

// logicGraphOutput returns the rule output of a finished graph run: the
// logic-output node's result, else the mapped result of its decision table.
func (s *Service) logicGraphOutput(
	ctx context.Context,
	logicKey string,
	input map[string]any,
	exec *wftypes.WorkflowExecution,
) (map[string]any, error) {
	zenOut, logicOut := extractGraphOutputs(exec)
	switch {
	case logicOut != nil:
		return logicOut, nil
	case zenOut != nil:
		return s.mapLogicOutput(ctx, logicKey, input, zenOut)
	default:
		return nil, errLogicGraphNoOutput
	}
}

// publishedLogicSource resolves what production runs for logicKey; the second
// result is false when nothing is published for it.
func (s *Service) publishedLogicSource(ctx context.Context, logicKey string) (*logicsvc.Source, bool, error) {
	src, err := s.logic.ResolveSource(ctx, logicKey, true)
	if apperr.IsConflict(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return src, true, nil
}

// hasLogicTables reports whether production has a decision table to evaluate
// for logicKey.
func (s *Service) hasLogicTables(ctx context.Context, logicKey string) (bool, error) {
	src, published, err := s.publishedLogicSource(ctx, logicKey)
	if err != nil || !published {
		return false, err
	}
	return len(src.Tables) > 0, nil
}

// isLogicPublished reports whether production has anything to run for
// logicKey: a published company revision or an inherited template.
func (s *Service) isLogicPublished(ctx context.Context, logicKey string) (bool, error) {
	_, published, err := s.publishedLogicSource(ctx, logicKey)
	return published, err
}
