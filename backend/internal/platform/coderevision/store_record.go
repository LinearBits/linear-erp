package coderevision

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RecordApplied keeps content as the resource's published revision: what its
// own write path has just applied (a live workflow saved by its editor). The
// revision published before it is superseded, so the list is the resource's
// version history. The resource row is left alone, since that write already
// happened, and with it the version token its editors save against. Content
// equal to the published revision's is not recorded again: the second result
// is false then. The caller has authorised the write it records.
func (s *Store) RecordApplied(ctx context.Context, resourceType, resourceID string, content any, summary string) (*Revision, bool, error) {
	raw, hash, err := marshalContent(content)
	if err != nil {
		return nil, false, err
	}
	sk := scopeForResource(ctx, resourceType, resourceID)
	var recorded *Revision
	err = s.withTx(ctx, func(ctx context.Context) error {
		if err := s.lockLiveSlot(ctx, sk); err != nil {
			return err
		}
		current, live, err := s.PublishedRef(ctx, resourceType, resourceID)
		if err != nil {
			return err
		}
		if live && current.ContentHash == hash {
			return nil
		}
		next, err := s.nextRevisionNumber(ctx, sk)
		if err != nil {
			return err
		}
		if err := s.supersedePublished(ctx, sk); err != nil {
			return err
		}
		user := tenant.FromContext(ctx).UserID
		now := time.Now()
		rev := &Revision{
			ID:             uuid.New().String(),
			TenantID:       sk.TenantID,
			CompanyID:      sk.CompanyID,
			ScopeLevel:     sk.ScopeLevel,
			ResourceType:   resourceType,
			ResourceID:     resourceID,
			RevisionNumber: next,
			Content:        raw,
			ContentHash:    hash,
			ChangeSummary:  summary,
			Status:         StatusPublished,
			SubmittedByID:  user,
			SubmittedAt:    &now,
			ApprovedByID:   user,
			ApprovedAt:     &now,
			CreatedByID:    user,
			CreatedAt:      now,
		}
		if live {
			rev.ParentRevisionID = current.ID
		}
		if err := s.insertRevision(ctx, rev); err != nil {
			return err
		}
		recorded = rev
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return recorded, recorded != nil, nil
}
