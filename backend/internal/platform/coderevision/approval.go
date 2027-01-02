package coderevision

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// SubmitForApproval creates a pending revision from draft content.
func (s *Store) SubmitForApproval(ctx context.Context, resourceType, resourceID string, content any, summary string) (*Revision, error) {
	// Permission first: a caller who may not submit learns nothing about the
	// resource's pending revisions.
	if err := checkSubmitPermission(ctx, s.authorizationPort()); err != nil {
		return nil, err
	}
	sk := scopeForResource(ctx, resourceType, resourceID)
	scope := tenant.FromContext(ctx)
	raw, hashStr, err := marshalContent(content)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "coderevision.marshal_content_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "coderevision.Store.SubmitForApproval"),
			slog.String(logging.FieldFailureStep, "marshal"),
			slog.String("resource_type", resourceType),
			slog.String("resource_id", resourceID),
		)
		return nil, err
	}
	var rev *Revision
	err = s.withTx(ctx, func(txCtx context.Context) error {
		if err := AcquireResourceLock(txCtx, s.querier(txCtx), sk.TenantID, sk.CompanyID, sk.ResourceType, sk.ResourceID); err != nil {
			return err
		}
		pending, err := s.hasPending(txCtx, sk)
		if err != nil {
			return err
		}
		if pending {
			return apperr.Validation("a revision is already pending approval for this resource")
		}
		nextNum, err := s.nextRevisionNumber(txCtx, sk)
		if err != nil {
			return err
		}
		now := time.Now()
		candidate := &Revision{
			ID:             uuid.New().String(),
			TenantID:       sk.TenantID,
			CompanyID:      sk.CompanyID,
			ScopeLevel:     sk.ScopeLevel,
			ResourceType:   resourceType,
			ResourceID:     resourceID,
			RevisionNumber: nextNum,
			Content:        raw,
			ContentHash:    hashStr,
			ChangeSummary:  summary,
			Status:         StatusPendingApproval,
			SubmittedByID:  scope.UserID,
			SubmittedAt:    &now,
			CreatedByID:    scope.UserID,
			CreatedAt:      now,
		}
		if err := s.insertRevision(txCtx, candidate); err != nil {
			return err
		}
		rev = candidate
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rev, nil
}

func (s *Store) hasPending(ctx context.Context, sk scopeKey) (bool, error) {
	const q = `SELECT EXISTS(
		SELECT 1 FROM code_revisions
		WHERE COALESCE(tenant_id::text,'') = COALESCE($1::text,'')
		  AND COALESCE(company_id,'') = COALESCE($2::text,'')
		  AND resource_type = $3 AND resource_id = $4 AND status = 'pending_approval')`
	var exists bool
	err := s.querier(ctx).QueryRow(ctx, q,
		nullableScopeID(sk.TenantID), nullableScopeID(sk.CompanyID), sk.ResourceType, sk.ResourceID,
	).Scan(&exists)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "coderevision.has_pending_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "coderevision.Store.hasPending"),
			slog.String(logging.FieldFailureStep, "query"),
			slog.String("resource_type", sk.ResourceType),
			slog.String("resource_id", sk.ResourceID),
		)
	}
	return exists, err
}

// ensureCompanyScope guards company-scoped revisions against cross-company access.
// Store.Get filters only by tenant_id, so a user with the approve/restore action
// in tenant T could otherwise operate on a revision belonging to a DIFFERENT
// company in the same tenant. Super/setup admins are exempt (they intentionally
// span companies), mirroring the Get tenant guard.
func ensureCompanyScope(ctx context.Context, rev *Revision) error {
	if rev.ScopeLevel != ScopeCompany {
		return nil
	}
	scope := tenant.FromContext(ctx)
	if scope.IsSuperAdmin() || scope.IsSetupAdmin() {
		return nil
	}
	if rev.CompanyID != scope.CompanyID {
		return apperr.NotFoundMsg("code revision not found")
	}
	return nil
}

// Approve publishes a pending revision after approval checks.
func (s *Store) Approve(ctx context.Context, revisionID string) (*Revision, error) {
	rev, err := s.pendingRevision(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	if rev.SubmittedByID != "" && rev.SubmittedByID == scope.UserID {
		return nil, apperr.Forbidden("approver must differ from submitter")
	}
	if err := checkApprovePermission(ctx, s.authorizationPort()); err != nil {
		return nil, err
	}
	return s.publishPending(ctx, rev, "coderevision.Store.Approve")
}

// PublishOwn publishes the caller's own pending revision without a second
// approver. It is for resources whose tenant has not turned on the approval
// gate, where publishing applies a change directly; callers make that
// decision. The caller still needs publish permission, and the revision is
// recorded as approved by its submitter.
func (s *Store) PublishOwn(ctx context.Context, revisionID string) (*Revision, error) {
	rev, err := s.pendingRevision(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	if rev.SubmittedByID != scope.UserID {
		return nil, apperr.Forbidden("only the submitter can publish a revision without approval")
	}
	if err := checkSubmitPermission(ctx, s.authorizationPort()); err != nil {
		return nil, err
	}
	return s.publishPending(ctx, rev, "coderevision.Store.PublishOwn")
}

// rejectRevisionSQL closes a revision that waits for approval and keeps who did
// it ($4) and when, in the columns of the approval. Somebody without an account
// in the workspace, such as an operator of the platform, is not named: the
// column holds members only, and the rejection counts all the same.
const rejectRevisionSQL = `UPDATE code_revisions r SET status = 'rejected', rejection_reason = $1, approved_at = $3,
		approved_by_id = (SELECT m.id FROM workspace_members m
			WHERE m.id::text = $4 AND (m.tenant_id IS NULL OR m.tenant_id = r.tenant_id))
	WHERE r.id = $2 AND r.status = 'pending_approval'`

// Withdraw takes back the caller's own pending revision, recording reason, so
// the resource is no longer blocked behind it. Unlike Reject it needs no
// approve permission, only the submit permission and authorship.
func (s *Store) Withdraw(ctx context.Context, revisionID, reason string) (*Revision, error) {
	rev, err := s.pendingRevision(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	if rev.SubmittedByID != tenant.FromContext(ctx).UserID {
		return nil, apperr.Forbidden("only the submitter can withdraw a revision")
	}
	if err := checkSubmitPermission(ctx, s.authorizationPort()); err != nil {
		return nil, err
	}
	now := time.Now()
	by := tenant.FromContext(ctx).UserID
	tag, err := s.querier(ctx).Exec(ctx, rejectRevisionSQL, nullable(reason), revisionID, now, by)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "coderevision.withdraw_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "coderevision.Store.Withdraw"),
			slog.String(logging.FieldFailureStep, "update_status"),
			slog.String("revision_id", revisionID),
		)
		return nil, fmt.Errorf("withdraw revision: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return nil, apperr.Validation("revision is no longer pending approval")
	}
	rev.Status = StatusRejected
	rev.RejectionReason = reason
	rev.decided(by, &now)
	return rev, nil
}

// pendingRevision loads a revision the caller's company may act on and
// requires it to be awaiting approval.
func (s *Store) pendingRevision(ctx context.Context, revisionID string) (*Revision, error) {
	rev, err := s.Get(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	if err := ensureCompanyScope(ctx, rev); err != nil {
		return nil, err
	}
	if rev.Status != StatusPendingApproval {
		return nil, apperr.Validation("revision is not pending approval")
	}
	return rev, nil
}

// publishPending supersedes the live revision and publishes rev, approved by
// the caller, in one transaction.
func (s *Store) publishPending(ctx context.Context, rev *Revision, location string) (*Revision, error) {
	scope := tenant.FromContext(ctx)
	now := time.Now()
	sk := scopeKey{
		ScopeLevel:   rev.ScopeLevel,
		TenantID:     rev.TenantID,
		CompanyID:    rev.CompanyID,
		ResourceType: rev.ResourceType,
		ResourceID:   rev.ResourceID,
	}
	if err := s.withTx(ctx, func(ctx context.Context) error {
		if err := s.lockLiveSlot(ctx, sk); err != nil {
			return err
		}
		if err := s.supersedePublished(ctx, sk); err != nil {
			return err
		}
		const q = `UPDATE code_revisions r SET status = 'published',
			approved_by_id = (SELECT m.id FROM workspace_members m
				WHERE m.id::text = $1 AND (m.tenant_id IS NULL OR m.tenant_id = r.tenant_id)),
			approved_at = $2
			WHERE r.id = $3 AND r.status = 'pending_approval'`
		tag, err := s.querier(ctx).Exec(ctx, q, scope.UserID, now, rev.ID)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "coderevision.approve_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, location),
				slog.String(logging.FieldFailureStep, "update_status"),
				slog.String("revision_id", rev.ID),
			)
			return fmt.Errorf("approve revision: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return apperr.Validation("revision is no longer pending approval")
		}
		return s.setPublishedRevision(ctx, rev.ResourceType, rev.ResourceID, rev.ID, rev.TenantID, rev.CompanyID)
	}); err != nil {
		return nil, err
	}
	rev.Status = StatusPublished
	rev.ApprovedByID = scope.UserID
	rev.ApprovedAt = &now
	return rev, nil
}

// Reject marks a pending revision as rejected.
func (s *Store) Reject(ctx context.Context, revisionID, reason string) (*Revision, error) {
	rev, err := s.Get(ctx, revisionID)
	if err != nil {
		return nil, err
	}
	if err := ensureCompanyScope(ctx, rev); err != nil {
		return nil, err
	}
	if rev.Status != StatusPendingApproval {
		return nil, apperr.Validation("revision is not pending approval")
	}
	if err := checkApprovePermission(ctx, s.authorizationPort()); err != nil {
		return nil, err
	}
	now := time.Now()
	by := tenant.FromContext(ctx).UserID
	tag, err := s.querier(ctx).Exec(ctx, rejectRevisionSQL, nullable(reason), revisionID, now, by)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "coderevision.reject_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "coderevision.Store.Reject"),
			slog.String(logging.FieldFailureStep, "update_status"),
			slog.String("revision_id", revisionID),
		)
		return nil, fmt.Errorf("reject revision: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return nil, apperr.Validation("revision is no longer pending approval")
	}
	rev.Status = StatusRejected
	rev.RejectionReason = reason
	rev.decided(by, &now)
	return rev, nil
}

// RequestLiveRestore submits a pending revision whose content matches a historical revision.
func (s *Store) RequestLiveRestore(ctx context.Context, sourceRevisionID, summary string) (*Revision, error) {
	var restored *Revision
	err := s.withTx(ctx, func(txCtx context.Context) error {
		source, err := s.Get(txCtx, sourceRevisionID)
		if err != nil {
			return err
		}
		if err := ensureCompanyScope(txCtx, source); err != nil {
			return err
		}
		if err := ensureRestoreTarget(txCtx, source); err != nil {
			return err
		}
		if summary == "" {
			summary = fmt.Sprintf("Back to version %d", source.RevisionNumber)
		}
		var content any
		if err := json.Unmarshal(source.Content, &content); err != nil {
			logging.InfraEvent(
				txCtx, slog.LevelError, "coderevision.restore.unmarshal_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "coderevision.Store.RequestLiveRestore"),
				slog.String(logging.FieldFailureStep, "unmarshal"),
				slog.String("source_revision_id", sourceRevisionID),
			)
			return fmt.Errorf("unmarshal source revision: %w", err)
		}
		restored, err = s.SubmitForApproval(txCtx, source.ResourceType, source.ResourceID, content, summary)
		if err != nil {
			return err
		}
		const q = `UPDATE code_revisions SET parent_revision_id = $1 WHERE id = $2`
		tag, err := s.querier(txCtx).Exec(txCtx, q, sourceRevisionID, restored.ID)
		if err != nil {
			logging.InfraEvent(
				txCtx, slog.LevelError, "coderevision.restore.set_parent_revision_id_failed",
				slog.String("failure_location", "coderevision.Store.RequestLiveRestore"),
				slog.String("module", "coderevision"),
				slog.String("operation", "restore_set_parent_revision_id"),
				slog.String("revision_id", restored.ID),
				slog.String("source_revision_id", sourceRevisionID),
				logging.ErrorAttr(err),
			)
			return fmt.Errorf("link restore revision: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return apperr.NotFoundMsg("new revision not found")
		}
		restored.ParentRevisionID = sourceRevisionID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return restored, nil
}
