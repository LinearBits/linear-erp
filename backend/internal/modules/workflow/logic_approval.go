package workflow

import (
	"context"

	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	"github.com/LinearBits/linear-erp/internal/platform/changenotify"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	tenantsettings "github.com/LinearBits/linear-erp/internal/platform/tenantsettings"
)

// PublishLogicResult is the outcome of publishing or approving a logic rule.
type PublishLogicResult = logicsvc.PublishResult

// tenantCtx extracts the tenant ID from the context for approval gate checks.
func tenantCtx(ctx context.Context) string {
	return tenant.FromContext(ctx).TenantID
}

// logicApprovalGateEnabled reads the tenant's approval gate. When the setting
// cannot be read the gate counts as on: the revision waits for a reviewer
// instead of a failed lookup letting a publish skip the second approver.
func (s *Service) logicApprovalGateEnabled(ctx context.Context) bool {
	enabled, err := tenantsettings.IsApprovalGateEnabled(ctx, s.repo.Pool(), tenantCtx(ctx))
	return enabled || err != nil
}

// LogicApprovalGate reports whether logic publishes of the tenant wait for a
// second approver. Unlike the publish path it reports a failed read.
func (s *Service) LogicApprovalGate(ctx context.Context) (bool, error) {
	return tenantsettings.IsApprovalGateEnabled(ctx, s.repo.Pool(), tenantCtx(ctx))
}

// SetLogicApprovalGate turns the tenant's logic approval gate on or off. It
// applies to the next publish: revisions already waiting keep waiting.
//
// The switch is what makes a second approver necessary, so every change of it
// is written to the audit trail with who made it: without the record, an
// administrator could switch it off, publish a rule alone and switch it back
// on, and nothing would show that the rule went live unreviewed.
func (s *Service) SetLogicApprovalGate(ctx context.Context, enabled bool) error {
	tctx := tenantCtx(ctx)
	before, err := tenantsettings.IsApprovalGateEnabled(ctx, s.repo.Pool(), tctx)
	if err != nil {
		return err
	}
	if err := tenantsettings.SetApprovalGateEnabled(ctx, s.repo.Pool(), tctx, enabled); err != nil {
		return err
	}
	if before != enabled {
		if s.audit != nil {
			action := logicApprovalGateOff
			if enabled {
				action = logicApprovalGateOn
			}
			s.audit.Write(ctx, logicApprovalGateAuditEntity, tenant.FromContext(ctx).TenantID, action,
				map[string]any{"enabled": enabled, "previous": before})
		}
		changenotify.Publish(ctx, s.repoPool(), changenotify.Event{
			Kind:     changenotify.KindLogic,
			TenantID: tctx,
		})
	}
	return nil
}

// Audit trail of the logic approval gate: the entity is the tenant's setting,
// the action says which way it was switched.
const (
	logicApprovalGateAuditEntity = "LogicApprovalGate"
	logicApprovalGateOn          = "logic_approval_gate_enabled"
	logicApprovalGateOff         = "logic_approval_gate_disabled"
)

// SubmitLogicForApproval validates the draft bundle and submits it for approval.
// Production keeps executing the published revision until it is approved.
func (s *Service) SubmitLogicForApproval(ctx context.Context, logicKey, changeSummary string) (*coderevision.Revision, error) {
	rev, err := s.logic.SubmitForApproval(ctx, logicKey, changeSummary)
	s.announceRuleRevision(ctx, rev)
	return rev, err
}

// PublishLogic creates a revision of the logic bundle. When the tenant's
// approval gate is enabled the revision stays pending until a reviewer calls
// ApproveLogicRevision; otherwise the submitter publishes it immediately.
func (s *Service) PublishLogic(ctx context.Context, logicKey, changeSummary string) (*PublishLogicResult, error) {
	res, err := s.logic.Publish(ctx, logicKey, changeSummary)
	if res != nil {
		s.announceRuleRevision(ctx, res.Revision)
	}
	return res, err
}

// UnpublishLogic takes the company's own version of a rule out of use. A
// built-in rule decides by its default again, and the draft stays.
func (s *Service) UnpublishLogic(ctx context.Context, logicKey string) (*PublishLogicResult, error) {
	return s.logic.Unpublish(ctx, logicKey)
}

// ApproveLogicRevision publishes a pending revision as a second approver.
func (s *Service) ApproveLogicRevision(ctx context.Context, logicKey, revisionID string) (*PublishLogicResult, error) {
	return s.logic.Approve(ctx, logicKey, revisionID)
}

// RejectLogicRevision rejects a pending logic revision.
func (s *Service) RejectLogicRevision(ctx context.Context, logicKey, revisionID, reason string) (*coderevision.Revision, error) {
	rev, err := s.logic.Reject(ctx, logicKey, revisionID, reason)
	s.announceRuleRevision(ctx, rev)
	return rev, err
}

// WithdrawLogicRevision lets the submitter take back their own pending revision.
func (s *Service) WithdrawLogicRevision(ctx context.Context, logicKey, revisionID, reason string) (*coderevision.Revision, error) {
	rev, err := s.logic.Withdraw(ctx, logicKey, revisionID, reason)
	s.announceRuleRevision(ctx, rev)
	return rev, err
}

// RequestLogicLiveRestore submits a pending revision to restore a historical snapshot live.
func (s *Service) RequestLogicLiveRestore(ctx context.Context, logicKey, revisionID, summary string) (*coderevision.Revision, error) {
	rev, err := s.logic.RequestLiveRestore(ctx, logicKey, revisionID, summary)
	s.announceRuleRevision(ctx, rev)
	return rev, err
}

// announceRuleRevision tells every open page that a change of a rule started
// or stopped waiting for approval. One that went live is announced where the
// kept rules are dropped (rulecache.Forget).
func (s *Service) announceRuleRevision(ctx context.Context, rev *coderevision.Revision) {
	if rev == nil || rev.Status == coderevision.StatusPublished {
		return
	}
	changenotify.Publish(ctx, s.repoPool(), changenotify.Event{
		Kind:      changenotify.KindLogic,
		TenantID:  rev.TenantID,
		CompanyID: rev.CompanyID,
		ID:        rev.ResourceID,
	})
}

// ListPendingLogicRevisions returns pending approval revisions for logic resources in scope.
func (s *Service) ListPendingLogicRevisions(ctx context.Context) ([]coderevision.Revision, error) {
	revisions, err := s.logic.ListPendingRevisions(ctx)
	return s.nameRevisions(ctx, revisions), err
}
