package logic

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func (s *Service) recordLogicExecutionFull(
	ctx context.Context,
	logicKey, workflowID, tableID string,
	input, output map[string]any,
	status, errMsg string,
	trace map[string]any,
	durationMs int,
) {
	inJSON := marshalLogicExecutionField(ctx, "input", redact.Map(input))
	outJSON := marshalLogicExecutionField(ctx, "output", redact.Map(output))
	traceJSON := marshalLogicExecutionField(ctx, "trace", ScrubExecutionTrace(trace))
	errMsg = redact.String(errMsg)
	ex := &LogicExecution{
		ID:              uuid.New().String(),
		LogicKey:        logicKey,
		WorkflowID:      workflowID,
		DecisionTableID: tableID,
		Status:          status,
		Input:           inJSON,
		Output:          outJSON,
		Error:           errMsg,
		Trace:           traceJSON,
		DurationMs:      durationMs,
		CreatedAt:       time.Now(),
	}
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
			slog.String("logic_key", logicKey),
			slog.String("status", status),
			slog.String(logging.FieldFailureLocation, "workflow.logic.runner.recordLogicExecutionFull"),
			slog.String(logging.FieldFailureStep, "create_execution"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
			slog.String("module", "workflow"),
			slog.String("operation", "record_logic_execution"),
		)
	}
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
			slog.String(logging.FieldFailureLocation, "workflow.logic.runner.recordLogicExecutionFull"),
			slog.String(logging.FieldFailureStep, "marshal_"+field),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindDomain)),
			slog.String("module", "workflow"),
			slog.String("operation", "record_logic_execution"),
		)
		return json.RawMessage("{}")
	}
	return raw
}
