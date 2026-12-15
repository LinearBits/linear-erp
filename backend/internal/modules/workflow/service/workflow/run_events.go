package workflowsvc

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// The domain events a finished run raises (events.WorkflowRunCompleted and
// events.WorkflowRunFailed), as the module manifest declares them.
const (
	RunCompletedEvent = string(events.WorkflowRunCompleted)
	RunFailedEvent    = string(events.WorkflowRunFailed)
)

// RunEvent is the domain event of a run that reached its end: completed, or
// error. It is raised once per run, after the run's record is stored.
type RunEvent struct {
	// Type is RunCompletedEvent or RunFailedEvent.
	Type        string
	TenantID    string
	CompanyID   string
	ExecutionID string
	// Payload is the event's body (see runEventPayload).
	Payload map[string]any
}

// runEnded raises the domain event of a run that reached its end. Only a run
// that completed or failed has one: a cancelled run was stopped on purpose.
func (s *Service) runEnded(run *reservedRun, final *wftypes.WorkflowExecution) {
	feed := s.cfg.RunFeed
	if feed == nil {
		return
	}
	var eventType string
	switch final.Status {
	case wftypes.StatusCompleted:
		eventType = RunCompletedEvent
	case wftypes.StatusError:
		eventType = RunFailedEvent
	default:
		return
	}
	ctx, cancel := context.WithTimeout(run.base, runPersistTimeout)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			logging.LogPanic(run.base, "workflow.run.event", r)
		}
	}()
	err := feed.RunEnded(ctx, RunEvent{
		Type:        eventType,
		TenantID:    final.TenantID,
		CompanyID:   final.CompanyID,
		ExecutionID: final.ID,
		Payload:     runEventPayload(final),
	})
	if err != nil {
		logging.InfraEvent(run.base, slog.LevelError, "workflow.execution.run_event_failed",
			logging.ErrorAttr(err),
			slog.String("execution_id", final.ID),
			slog.String("event_type", eventType),
			slog.String(logging.FieldFailureLocation, "workflow.run.runEnded"),
		)
	}
}

// runEventPayload is the body of workflow.run.completed and
// workflow.run.failed. It names the run and how it went; node inputs and
// outputs stay in the run record, which a subscriber reads by execution_id.
func runEventPayload(run *wftypes.WorkflowExecution) map[string]any {
	payload := map[string]any{
		"execution_id":  run.ID,
		"workflow_id":   run.WorkflowID,
		"workflow_name": run.WorkflowName,
		// A run is named by its workflow: `{{entity.name}}` and the runs
		// list's record name read it.
		"name":   run.WorkflowName,
		"status": run.Status,
		"mode":   run.Mode,
	}
	if run.RetryOf != "" {
		payload["retry_of"] = run.RetryOf
	}
	if run.StartedAt != nil {
		payload["started_at"] = run.StartedAt.UTC().Format(time.RFC3339Nano)
	}
	if run.EndedAt != nil {
		payload["ended_at"] = run.EndedAt.UTC().Format(time.RFC3339Nano)
	}
	if run.StartedAt != nil && run.EndedAt != nil {
		payload["duration_ms"] = run.EndedAt.Sub(*run.StartedAt).Milliseconds()
	}
	if run.Status != wftypes.StatusError {
		return payload
	}
	payload["error"] = redact.String(run.Error)
	if failed := lastFailedNode(run.NodeExecutions); failed != nil {
		payload["failed_node_id"] = failed.NodeID
		payload["error_code"] = failed.ErrorCode
	}
	return payload
}

// lastFailedNode is the node whose failure a failed run reports.
func lastFailedNode(nodes []wftypes.NodeExecution) *wftypes.NodeExecution {
	for i := len(nodes) - 1; i >= 0; i-- {
		if nodes[i].Status == wftypes.StatusError {
			return &nodes[i]
		}
	}
	return nil
}
