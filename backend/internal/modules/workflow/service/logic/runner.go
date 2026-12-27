package logic

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

const (
	logicModeTableOnly = "table_only"
	// logicStatusOK/logicStatusError MUST match the status CHECK constraint on
	// logic_executions (migration 000143: 'pending','running','success','error',
	// 'skipped'). "success"/"error" are the only terminal values the constraint
	// accepts — using "completed" here silently fails the INSERT (see the error
	// surfacing in recordLogicExecution).
	logicStatusOK    = "success"
	logicStatusError = "error"
)

// ExecuteLogic evaluates a logic key against one resolved Source: the
// published revision (or inherited template) when req.RequirePublished, the
// company draft otherwise.
//
// A rule with a graph runs its graph; a rule without one evaluates its own
// table. req.TableID evaluates that one table of the rule instead. When a
// published graph fails the failure is the result. Only simulate falls back to
// the rule's own table after a graph failure, and marks the result with
// FallbackUsed.
func (s *Service) ExecuteLogic(ctx context.Context, logicKey string, req ExecuteLogicRequest) (*SimulateLogicResponse, error) {
	start := time.Now()
	entry := s.hooks.CatalogEntryByKey(logicKey)
	if entry == nil {
		return nil, s.hooks.ErrNotFound()
	}

	input := req.Input
	if input == nil {
		input = map[string]any{}
	}
	if err := s.hooks.ValidateLogicInput(logicKey, input); err != nil {
		return nil, apperr.BadRequest("invalid input: " + err.Error())
	}

	src, err := s.ResolveSource(ctx, logicKey, req.RequirePublished)
	if err != nil {
		return nil, s.sourceLookupError(ctx, err)
	}

	resp, tableID, err := s.evaluate(ctx, logicKey, src, input, req)
	if err != nil {
		return nil, err
	}

	durationMs := int(time.Since(start).Milliseconds())
	if resp.Trace == nil {
		resp.Trace = map[string]any{}
	}
	resp.Trace["duration_ms"] = durationMs
	if src.Tier != "" {
		resp.Trace["source"] = src.Tier
	}
	if src.RevisionID != "" {
		resp.Trace["revision_id"] = src.RevisionID
		resp.Trace["revision"] = src.RevisionNumber
	}

	status := logicStatusOK
	if resp.Error != "" || (len(resp.Output) == 0 && !entry.MayBeSilent) {
		status = logicStatusError
	}
	if !req.RequirePublished {
		// Trying a draft decides nothing.
		return resp, nil
	}
	about := recordOf(ctx, entry, src.Tier, req.About, input)
	store := func() {
		s.recordLogicExecution(ctx, &LogicExecution{
			LogicKey: logicKey, WorkflowID: src.WorkflowID, DecisionTableID: tableID,
			EntityType: about.Entity, EntityID: about.ID,
			Status: status, Error: resp.Error, DurationMs: durationMs,
		}, input, resp.Output, resp.Trace)
	}
	if status == logicStatusOK && req.Keep != nil {
		req.Keep(resp.Output, store)
		return resp, nil
	}
	store()
	return resp, nil
}

// recordOf is the record a decision of the rule from tier is kept with: the one
// the caller names, else the one the rule is told. Nobody acts on the standard
// version of a rule that is an example, so it decides about no record.
func recordOf(ctx context.Context, entry *CatalogEntry, tier string, named RecordRef, input map[string]any) RecordRef {
	if named.ID != "" {
		return named
	}
	subject, decides := runner.SubjectOf(ctx)
	if !decides || entry == nil || (entry.Example && tier == wftypes.TemplateScopePlatform) {
		return RecordRef{}
	}
	entity, id := subject.Entity, subject.ID
	if id == "" && entry.RecordOf != nil {
		entity, id = entry.RecordOf(input)
	}
	if id == "" {
		return RecordRef{}
	}
	return RecordRef{Entity: rulehooks.RecordName(entity), ID: id}
}

// sourceLookupError reports why an evaluation has no source. A rule that is
// unknown, unpublished or refused is the caller's answer. Any other failure is
// a lookup that did not complete: it fails the evaluation and is never read as
// "nothing to run", so no fallback answers in its place.
func (s *Service) sourceLookupError(ctx context.Context, err error) error {
	if apperr.IsClientStatus(err) || errors.Is(err, s.hooks.ErrNotFound()) {
		return err
	}
	return logging.LogInfraErrorAndReturn(ctx, "workflow.logic.runner.resolve_source_failed", "workflow.logic.runner.ExecuteLogic", "resolve_source", err)
}

// evaluate runs the source and returns the response with the id of the table
// it evaluated directly ("" for a graph run).
func (s *Service) evaluate(
	ctx context.Context,
	logicKey string,
	src *Source,
	input map[string]any,
	req ExecuteLogicRequest,
) (*SimulateLogicResponse, string, error) {
	if pinned := strings.TrimSpace(req.TableID); pinned != "" {
		table, ok := src.table(pinned)
		if !ok {
			return nil, "", apperr.BadRequest(fmt.Sprintf("decision table %q does not belong to logic %q", pinned, logicKey))
		}
		return s.evaluateTable(ctx, logicKey, input, table), table.ID, nil
	}

	if !s.hooks.CatalogUsesGraph(logicKey) || len(src.Graph.Nodes) == 0 {
		table, err := ownTable(logicKey, src)
		if err != nil {
			return nil, "", err
		}
		return s.evaluateTable(ctx, logicKey, input, table), table.ID, nil
	}

	graphResp := s.hooks.ExecuteGraph(ctx, logicKey, src, input)
	graphFailed := graphResp.Error != "" && len(graphResp.Output) == 0
	if !graphFailed || req.RequirePublished || len(src.Tables) == 0 {
		return graphResp, "", nil
	}

	fallback := s.evaluateTable(ctx, logicKey, input, src.Tables[0])
	if fallback.Error != "" {
		return graphResp, "", nil
	}
	fallback.FallbackUsed = true
	fallback.Trace["graph_error"] = graphResp.Error
	if graphResp.Trace != nil {
		fallback.Trace["graph_attempt"] = graphResp.Trace
	}
	return fallback, src.Tables[0].ID, nil
}

func ownTable(logicKey string, src *Source) (workflowbundle.RevisionTable, error) {
	if len(src.Tables) == 0 {
		return workflowbundle.RevisionTable{}, apperr.Validation(fmt.Sprintf("no decision tables configured for %q", logicKey))
	}
	return src.Tables[0], nil
}

// evaluateTable evaluates one decision table and maps its result to the rule's
// output. Evaluation problems are reported in the response, like graph errors.
func (s *Service) evaluateTable(
	ctx context.Context,
	logicKey string,
	input map[string]any,
	table workflowbundle.RevisionTable,
) *SimulateLogicResponse {
	resp := &SimulateLogicResponse{Trace: map[string]any{
		"mode":        logicModeTableOnly,
		"table_steps": []map[string]any{{"table_id": table.ID, "name": table.Name}},
	}}
	jdm, err := decisiontable.MarshalDecisionTableContent(table.Content)
	if err != nil {
		resp.Error = EvaluationError(err)
		return resp
	}
	explained, err := plogic.NewZen().ExplainPath(jdm, EnrichLogicTableInput(logicKey, input))
	if err != nil {
		resp.Error = EvaluationError(err)
		return resp
	}
	resp.Trace["decision_path"] = DecisionPath(explained.Trace)
	output, err := s.MapLogicOutput(ctx, logicKey, input, explained.Result)
	if err != nil {
		resp.Error = EvaluationError(err)
		return resp
	}
	resp.Output = output
	if err := s.hooks.ValidateLogicOutput(logicKey, output); err != nil {
		resp.Error = EvaluationError(err)
	}
	return resp
}

// DecisionPathStep is one step a decision ran: what a stored execution keeps
// of the engine's trace to say which rows matched, which branches were taken
// and what came out.
type DecisionPathStep struct {
	NodeID       string               `json:"nodeId"`
	Name         string               `json:"name"`
	Type         string               `json:"type"`
	Order        int                  `json:"order"`
	MatchedRules []string             `json:"matchedRules,omitempty"`
	Branches     []string             `json:"branches,omitempty"`
	Changed      []plogic.FieldChange `json:"changed,omitempty"`
}

// DecisionPath is the trace of a decision reduced to its path: of the input
// and output of each step only the difference stays, since the execution
// records both once.
func DecisionPath(trace []plogic.TraceStep) []DecisionPathStep {
	out := make([]DecisionPathStep, 0, len(trace))
	for _, step := range trace {
		out = append(out, DecisionPathStep{
			NodeID:       step.NodeID,
			Name:         step.Name,
			Type:         step.Type,
			Order:        step.Order,
			MatchedRules: step.MatchedRules,
			Branches:     step.Branches,
			Changed:      withoutSecrets(step.Changes()),
		})
	}
	return out
}

// EvaluationError is the message a failed evaluation reports in its response:
// the plain message of a typed error, the error text otherwise.
func EvaluationError(err error) string {
	if apperr.IsClientStatus(err) {
		return apperr.ClientMessage(err)
	}
	return err.Error()
}
