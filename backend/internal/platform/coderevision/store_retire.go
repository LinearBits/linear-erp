package coderevision

import (
	"context"
	"fmt"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RetireOptions qualifies a Retire.
type RetireOptions struct {
	// ApprovalRequired says that production changes of the resource need an
	// approver (the tenant's approval gate is on). Retiring a live revision
	// then needs the approve permission on top of the publish permission.
	ApprovalRequired bool
	// Reason is recorded on a pending revision the retire closes.
	Reason string
}

// Retirement reports what a Retire changed.
type Retirement struct {
	// Published is true when a live revision was superseded: production no
	// longer runs a revision of the resource.
	Published bool
	// Pending is true when a revision awaiting approval was rejected.
	Pending bool
}

// openRevision is a revision that is live or awaiting approval.
type openRevision struct {
	id          string
	status      RevisionStatus
	submittedBy string
}

// Retire ends every open revision of a resource in the caller's scope, so
// nothing is published for it and nothing can be approved onto it later (for
// example when a company override is reset to the inherited template). The
// live revision is superseded and a pending one is rejected; history is kept.
// Resource rows are not touched: the caller removes or resets them in the same
// transaction.
//
// Superseding the live revision changes what production runs, so it needs
// what a publish needs: the publish permission, and the approve permission
// where approval is required. Closing a pending revision follows Withdraw and
// Reject: its submitter needs the publish permission, anyone else the approve
// permission. A resource with no open revision needs no permission and
// reports a zero Retirement.
func (s *Store) Retire(ctx context.Context, resourceType, resourceID string, opts RetireOptions) (Retirement, error) {
	sk := scopeForResource(ctx, resourceType, resourceID)
	var done Retirement
	err := s.withTx(ctx, func(ctx context.Context) error {
		if err := s.lockLiveSlot(ctx, sk); err != nil {
			return err
		}
		open, err := s.lockOpenRevisions(ctx, sk)
		if err != nil {
			return err
		}
		// Every check passes before anything is written.
		for _, rev := range open {
			if err := s.checkRetirePermission(ctx, rev, opts); err != nil {
				return err
			}
		}
		for _, rev := range open {
			if rev.status != StatusPendingApproval {
				done.Published = true
				continue
			}
			if err := s.rejectPending(ctx, sk, rev.id, opts.Reason); err != nil {
				return err
			}
			done.Pending = true
		}
		if !done.Published {
			return nil
		}
		return s.supersedePublished(ctx, sk)
	})
	if err != nil {
		return Retirement{}, err
	}
	return done, nil
}

// lockOpenRevisions returns the live and pending revisions of a resource and
// locks their rows until the transaction ends, so a concurrent approval cannot
// publish a revision between the permission check and the retire.
func (s *Store) lockOpenRevisions(ctx context.Context, sk scopeKey) ([]openRevision, error) {
	const q = `SELECT id, status, COALESCE(submitted_by_id::text,'') FROM code_revisions
		WHERE COALESCE(tenant_id::text,'') = COALESCE($1::text,'')
		  AND COALESCE(company_id,'') = COALESCE($2::text,'')
		  AND resource_type = $3 AND resource_id = $4
		  AND status IN ('published', 'pending_approval')
		FOR UPDATE`
	rows, err := s.querier(ctx).Query(ctx, q, nullableScopeID(sk.TenantID), nullableScopeID(sk.CompanyID), sk.ResourceType, sk.ResourceID)
	if err != nil {
		logRevisionFailure(ctx, "coderevision.retire_failed", "coderevision.Store.Retire", "lock_open_revisions", sk.ResourceType, sk.ResourceID, err)
		return nil, fmt.Errorf("lock open revisions: %w", err)
	}
	defer rows.Close()
	var open []openRevision
	for rows.Next() {
		var rev openRevision
		if err := rows.Scan(&rev.id, &rev.status, &rev.submittedBy); err != nil {
			logRevisionFailure(ctx, "coderevision.retire_failed", "coderevision.Store.Retire", "scan_open_revisions", sk.ResourceType, sk.ResourceID, err)
			return nil, fmt.Errorf("scan open revision: %w", err)
		}
		open = append(open, rev)
	}
	if err := rows.Err(); err != nil {
		logRevisionFailure(ctx, "coderevision.retire_failed", "coderevision.Store.Retire", "open_revisions_rows", sk.ResourceType, sk.ResourceID, err)
		return nil, fmt.Errorf("read open revisions: %w", err)
	}
	return open, nil
}

func (s *Store) checkRetirePermission(ctx context.Context, rev openRevision, opts RetireOptions) error {
	authz := s.authorizationPort()
	if rev.status == StatusPendingApproval {
		if rev.submittedBy != "" && rev.submittedBy == tenant.FromContext(ctx).UserID {
			return checkSubmitPermission(ctx, authz)
		}
		return checkApprovePermission(ctx, authz)
	}
	if err := checkSubmitPermission(ctx, authz); err != nil {
		return err
	}
	if opts.ApprovalRequired {
		return checkApprovePermission(ctx, authz)
	}
	return nil
}

// rejectPending closes a revision that is awaiting approval.
func (s *Store) rejectPending(ctx context.Context, sk scopeKey, revisionID, reason string) error {
	const q = `UPDATE code_revisions SET status = 'rejected', rejection_reason = $1
		WHERE id = $2 AND status = 'pending_approval'`
	tag, err := s.querier(ctx).Exec(ctx, q, nullable(reason), revisionID)
	if err != nil {
		logRevisionFailure(ctx, "coderevision.retire_failed", "coderevision.Store.Retire", "reject_pending", sk.ResourceType, sk.ResourceID, err)
		return fmt.Errorf("reject pending revision: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return apperr.Validation("revision is no longer pending approval")
	}
	return nil
}
