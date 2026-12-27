package workflowsvc

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/erp"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// ExecuteAsync starts a production run of an enabled workflow and returns its
// submitted record immediately; the graph runs in the background and callers
// poll GET /executions/{id}. A params["_idempotency_key"] that is already
// taken is a conflict naming the execution that holds it.
func (s *Service) ExecuteAsync(ctx context.Context, workflowID string, params map[string]any) (*wftypes.WorkflowExecution, error) {
	return s.startAsync(ctx, runRequest{
		workflowID:      workflowID,
		mode:            wftypes.ExecutionModeManual,
		env:             s.envWithParameters(params, false),
		rejectDuplicate: true,
	})
}

// ExecuteTestAsync starts a test run of the saved draft, enabled or not, and
// returns its submitted record immediately. Test runs are recorded with
// mode=test and stay out of production run history.
func (s *Service) ExecuteTestAsync(ctx context.Context, workflowID string, params map[string]any) (*wftypes.WorkflowExecution, error) {
	return s.startAsync(ctx, runRequest{
		workflowID: workflowID,
		mode:       wftypes.ExecutionModeTest,
		env:        s.envWithParameters(params, true),
	})
}

// envWithParameters builds the env of a run a user starts: the caller's env
// with the run parameters laid over its own. A test run may stand a sample
// event in for its trigger (wftypes.TestTriggerParam); any other run ignores
// one.
func (s *Service) envWithParameters(params map[string]any, testRun bool) func(context.Context) (nodes.Env, error) {
	return func(ctx context.Context) (nodes.Env, error) {
		env := s.cfg.EnvForContext(ctx)
		trigger, params, err := takeTestTrigger(params)
		if err != nil {
			return env, err
		}
		env.Parameters = mergeParameters(env.Parameters, params)
		env.TestRun = testRun
		if testRun && trigger != nil {
			if err := applyTestTrigger(ctx, &env, trigger); err != nil {
				return env, err
			}
			s.nameTestActor(ctx, &env)
			return env, nil
		}
		readRunRecord(ctx, &env)
		return env, nil
	}
}

// nameTestActor fills who a test run's sample event is caused by: the person
// running the test. The listener does the same for a real event.
func (s *Service) nameTestActor(ctx context.Context, env *nodes.Env) {
	if env.ERPTrigger == nil || env.ERPTrigger.ActorID == "" || s.cfg.ActorNames == nil {
		return
	}
	email, name, err := s.cfg.ActorNames(ctx, env.ERPTrigger.ActorID)
	if err != nil {
		return
	}
	env.ERPTrigger.ActorEmail, env.ERPTrigger.ActorName = email, name
}

// RunRecordNameParam is the run parameter that carries the display name of the
// record a run was started from ("Run for this record"). The run lists show
// it; without it they could only show the record's id.
const RunRecordNameParam = "entityName"

// namedRecord is the record a start names: the execute endpoint says entityType
// and entityId, a function call entity_type and entity_id.
func namedRecord(params map[string]any) (entityType, entityID string) {
	read := func(keys ...string) string {
		for _, key := range keys {
			value, _ := params[key].(string)
			if value = strings.TrimSpace(value); value != "" {
				return value
			}
		}
		return ""
	}
	return read("entityType", "entity_type"), read("entityId", "entity_id")
}

// readRunRecord makes a run that names the record it is started for know that
// record: its values for the templates and its name for the run lists. It is
// read as the caller, so a record the caller may not read stays unknown; the
// run starts either way.
func readRunRecord(ctx context.Context, env *nodes.Env) {
	entityType, entityID := namedRecord(env.Parameters)
	if entityType == "" || entityID == "" {
		return
	}
	env.Parameters = maps.Clone(env.Parameters)
	env.Parameters["entityType"], env.Parameters["entityId"] = entityType, entityID
	if env.CRUD == nil {
		return
	}
	record, err := env.CRUD.Get(ctx, entityType, entityID)
	if err != nil {
		return
	}
	env.Record = record
	nameRunRecord(env, record)
}

func nameRunRecord(env *nodes.Env, record map[string]any) {
	if name := erp.RecordName(record); name != "" {
		env.Parameters = mergeParameters(env.Parameters, map[string]any{RunRecordNameParam: name})
	}
}

// RetryExecution starts a new run that replays a failed or cancelled one: the
// same parameters and the same trigger payload, against the workflow as it is
// now (so a fix to the workflow takes effect). The new run is linked to the
// original through RetryOf and runs in the background like ExecuteAsync. A
// retried test run stays a test run. The retry of a run a person can start
// (manual, test, or the replay of a webhook or schedule payload) acts as the
// user who retries it, with that user's own permissions, never the owner's
// (see actAs). A run of the ERP event trigger queue is queued again and runs
// as the workflow owner, like the original.
//
// The trigger step is not skipped on a retry from the start: it answers the
// stored payload again (the same webhook body, event or schedule tick), so the
// steps behind it read what the original run read.
//
// req.From chooses where the retry begins. From the start (the default) every
// step runs again. From the failed step, the steps the original completed are
// kept, with their results, and the run resumes at the step that failed; that
// is refused (409, with the reason) when those results cannot be carried over
// (see resumeOf), and for a run of the event trigger queue, which is always
// replayed whole.
func (s *Service) RetryExecution(ctx context.Context, originalExecID string, req wftypes.RetryExecutionRequest) (*wftypes.WorkflowExecution, error) {
	from, err := retryFrom(req.From)
	if err != nil {
		return nil, err
	}
	original, err := s.repo().GetExecution(ctx, originalExecID)
	if err != nil {
		return nil, err
	}
	// Only a run that did not finish may be retried: re-running a completed
	// (or still running) execution repeats its side effects.
	switch original.Status {
	case wftypes.StatusError, wftypes.StatusCancelled:
	default:
		return nil, apperr.BadRequest(fmt.Sprintf("only failed or cancelled executions can be retried (status %q)", original.Status))
	}
	if original.Input.Queued() && from == wftypes.RetryFromFailed {
		return nil, resumeRefused(ResumeRefusedQueuedRun, "",
			"a run started by an ERP event is replayed through the event queue, which runs it whole")
	}
	slot, err := s.retrySlot(ctx, original)
	if err != nil {
		return nil, err
	}
	if original.Input.Queued() {
		// An ERP event run goes back through the event trigger queue, which
		// replays the event it stored, under a key of its own: the original's
		// key stays with the original, and a failed retry can be retried again.
		trigger, origin, err := decodeERPEventTrigger(original)
		if err != nil {
			return nil, err
		}
		if slot == "" {
			slot = "retry:" + originalExecID + ":" + uuid.NewString()
		}
		return s.queueERPTrigger(ctx, original.WorkflowID, trigger, origin, original.DeduplicationKey+":"+slot, originalExecID)
	}
	mode := wftypes.ExecutionModeRetry
	if original.Mode == wftypes.ExecutionModeTest {
		mode = wftypes.ExecutionModeTest
	}
	run := runRequest{
		workflowID: original.WorkflowID,
		mode:       mode,
		env:        func(ctx context.Context) (nodes.Env, error) { return s.replayEnv(ctx, original) },
		retryOf:    original.ID,
		key:        slot,
	}
	if from == wftypes.RetryFromFailed {
		run.resume = func(wf *wftypes.Workflow) (*wfexec.Resume, error) { return resumeOf(original, wf) }
	}
	return s.startAsync(ctx, run)
}

// ListExecutions returns one page of the scope's run history and the total
// number of runs matching the filter.
func (s *Service) ListExecutions(ctx context.Context, filter wftypes.ExecutionListFilter) (wftypes.ExecutionPage, error) {
	return s.repo().ListExecutions(ctx, filter)
}

// GetExecution returns a single execution by id, scoped, with the client-safe
// view of what it started with. While the run executes, its nodes carry their
// live state: pending, executing, or their record once they finished. A run
// that ended without reporting back (its server stopped) has those live
// states settled, so no step is shown running in a run that is over.
func (s *Service) GetExecution(ctx context.Context, id string) (*wftypes.WorkflowExecution, error) {
	exec, err := s.repo().GetExecution(ctx, id)
	if err != nil {
		return nil, err
	}
	if exec.Status != wftypes.StatusSubmitted && exec.Status != wftypes.StatusExecuting {
		exec.NodeExecutions = settleLiveNodes(exec.NodeExecutions)
	}
	exposeRunInput(exec)
	if exec.Definition != nil {
		exec.StepsVersion = wftypes.StepsVersion(exec.Definition.Nodes, exec.Definition.Edges)
	}
	return exec, nil
}
