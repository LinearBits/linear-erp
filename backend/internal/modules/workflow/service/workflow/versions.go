package workflowsvc

import (
	"context"
	"log/slog"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// RevisionContent is what a version of a workflow keeps: what it does and
// what it is called. RollbackWorkflow restores the same shape.
func RevisionContent(wf *wftypes.Workflow) map[string]any {
	return map[string]any{
		"name":        wf.Name,
		"description": wf.Description,
		"trigger":     wf.Trigger,
		"runtime":     wf.Runtime,
		"nodes":       wf.Nodes,
		"edges":       wf.Edges,
	}
}

// recordLiveVersion keeps what a live automation now runs in its version
// history: every save of a live workflow and every switch-on is a version
// that ran. The save already happened, so a failure to record it is logged
// and does not fail the save. A logic rule keeps its own published revisions.
func (s *Service) recordLiveVersion(ctx context.Context, wf *wftypes.Workflow, summary string) {
	if wf == nil || !wf.Enabled || wf.PublishedRevisionID != "" || s.revs() == nil || !isAutomationKind(wf.Kind) {
		return
	}
	if _, _, err := s.revs().RecordApplied(ctx, coderevision.ResourceWorkflow, wf.ID, RevisionContent(wf), summary); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.version.record_failed",
			logging.ErrorAttr(err),
			slog.String("workflow_id", wf.ID),
			slog.String(logging.FieldFailureLocation, "workflow.Service.recordLiveVersion"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
		)
	}
}

func isAutomationKind(kind string) bool {
	switch kind {
	case "", "workflow", "automation":
		return true
	}
	return false
}
