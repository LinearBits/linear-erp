package logic

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// recordLogicExecution keeps one run of a rule: ex says which rule ran, about
// what and how it ended.
func (s *Service) recordLogicExecution(ctx context.Context, ex *LogicExecution, input, output, trace map[string]any) {
	ex.ID = uuid.New().String()
	if ex.AskedBy = askedBy(ctx, ex.AskedBy); ex.AskedBy != nil {
		trace = maps.Clone(trace)
		if trace == nil {
			trace = map[string]any{}
		}
		trace[askedByKey] = ex.AskedBy
	}
	ex.Input = marshalLogicExecutionField(ctx, "input", redact.Map(input))
	ex.Output = marshalLogicExecutionField(ctx, "output", redact.Map(output))
	ex.Trace = marshalLogicExecutionField(ctx, "trace", ScrubExecutionTrace(trace))
	ex.Error = redact.String(ex.Error)
	ex.CreatedAt = time.Now()
	if s.auditWriter != nil {
		s.auditWriter.enqueue(ctx, ex)
		return
	}
	if err := s.repo.CreateLogicExecution(ctx, ex); err != nil {
		// Never block the caller on an audit-log write, but do NOT swallow it:
		// a silent failure here is exactly what hid the status-vocabulary bug
		// (a rejected CHECK constraint meant successful runs were never audited).
		logging.InfraEvent(
			ctx,
			slog.LevelError,
			"workflow.logic.persist_execution_audit_failed",
			logging.ErrorAttr(err),
			slog.String("logic_key", ex.LogicKey),
			slog.String("status", ex.Status),
			slog.String(logging.FieldFailureLocation, "workflow.logic.runner.recordLogicExecution"),
			slog.String(logging.FieldFailureStep, "create_execution"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
			slog.String("module", "workflow"),
			slog.String("operation", "record_logic_execution"),
		)
	}
}

// askedByKey is where the trace of a stored decision says who asked.
const askedByKey = "asked_by"

// askedBy completes who asks for a decision under ctx. known names the person
// when it is not the one ctx acts for: whoever started a process, and not who
// answered it.
func askedBy(ctx context.Context, known *wftypes.AskedBy) *wftypes.AskedBy {
	run := nodes.RunOf(ctx)
	asked := wftypes.AskedBy{UserID: tenant.FromContext(ctx).UserID, WorkflowID: run.WorkflowID, RunID: run.ID}
	if known != nil && known.UserID != "" {
		asked.UserID = known.UserID
	}
	if asked == (wftypes.AskedBy{}) {
		return nil
	}
	return &asked
}

// readAskedBy takes who asked out of the traces of stored decisions.
func readAskedBy(runs []LogicExecution) []LogicExecution {
	for i := range runs {
		var trace struct {
			AskedBy *wftypes.AskedBy `json:"asked_by"`
		}
		if json.Unmarshal(runs[i].Trace, &trace) == nil {
			runs[i].AskedBy = trace.AskedBy
		}
	}
	return runs
}

func marshalLogicExecutionField(ctx context.Context, field string, v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		logging.InfraEvent(
			ctx,
			slog.LevelError,
			"workflow.logic.marshal_execution_field_failed",
			logging.ErrorAttr(err),
			slog.String("field", field),
			slog.String(logging.FieldFailureLocation, "workflow.logic.runner.recordLogicExecution"),
			slog.String(logging.FieldFailureStep, "marshal_"+field),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindDomain)),
			slog.String("module", "workflow"),
			slog.String("operation", "record_logic_execution"),
		)
		return json.RawMessage("{}")
	}
	return raw
}
