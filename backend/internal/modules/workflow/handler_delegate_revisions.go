package workflow

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

type revisionServiceAdapter struct {
	svc *Service
}

func (a revisionServiceAdapter) SubmitLogicForApproval(ctx context.Context, logicKey, changeSummary string) (*coderevision.Revision, error) {
	return a.svc.SubmitLogicForApproval(ctx, logicKey, changeSummary)
}

func (a revisionServiceAdapter) ApproveLogicRevision(ctx context.Context, logicKey, revisionID string) (any, error) {
	return a.svc.ApproveLogicRevision(ctx, logicKey, revisionID)
}

func (a revisionServiceAdapter) RejectLogicRevision(ctx context.Context, logicKey, revisionID, reason string) (*coderevision.Revision, error) {
	return a.svc.RejectLogicRevision(ctx, logicKey, revisionID, reason)
}

func (a revisionServiceAdapter) WithdrawLogicRevision(ctx context.Context, logicKey, revisionID, reason string) (*coderevision.Revision, error) {
	return a.svc.WithdrawLogicRevision(ctx, logicKey, revisionID, reason)
}

func (a revisionServiceAdapter) RollbackLogic(ctx context.Context, logicKey, revisionID string) (any, error) {
	return a.svc.RollbackLogic(ctx, logicKey, revisionID)
}

func (a revisionServiceAdapter) RequestLogicLiveRestore(ctx context.Context, logicKey, revisionID, changeSummary string) (*coderevision.Revision, error) {
	return a.svc.RequestLogicLiveRestore(ctx, logicKey, revisionID, changeSummary)
}

func (a revisionServiceAdapter) ListPendingLogicRevisions(ctx context.Context) ([]coderevision.Revision, error) {
	return a.svc.ListPendingLogicRevisions(ctx)
}

func (a revisionServiceAdapter) SubmitWorkflowForApproval(ctx context.Context, id, summary string) (*coderevision.Revision, error) {
	return a.svc.SubmitWorkflowForApproval(ctx, id, summary)
}

func (a revisionServiceAdapter) ApproveWorkflowRevision(ctx context.Context, id, revisionID string) (any, error) {
	return a.svc.ApproveWorkflowRevision(ctx, id, revisionID)
}

func (a revisionServiceAdapter) RejectWorkflowRevision(ctx context.Context, id, revisionID, reason string) (*coderevision.Revision, error) {
	return a.svc.RejectWorkflowRevision(ctx, id, revisionID, reason)
}

func (a revisionServiceAdapter) WithdrawWorkflowRevision(ctx context.Context, id, revisionID, reason string) (*coderevision.Revision, error) {
	return a.svc.WithdrawWorkflowRevision(ctx, id, revisionID, reason)
}

func (a revisionServiceAdapter) RollbackWorkflow(ctx context.Context, id, revisionID string, version time.Time) (any, error) {
	return a.svc.RollbackWorkflow(ctx, id, revisionID, version)
}

func (a revisionServiceAdapter) RequestWorkflowLiveRestore(ctx context.Context, id, revisionID, summary string) (*coderevision.Revision, error) {
	return a.svc.RequestWorkflowLiveRestore(ctx, id, revisionID, summary)
}
