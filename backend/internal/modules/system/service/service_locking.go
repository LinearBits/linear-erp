package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// DocumentLocking takes, refreshes, releases or reports an edit lock on one
// document. A lock belongs to the user who took it: only that user can refresh
// or release it, and it lapses on its own at expires_at.
func (s *DefaultService) DocumentLocking(ctx context.Context, req types.DocumentLockRequest) (types.DocumentLockResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.DocumentLocking")
	defer span.End()
	if err := req.Validate(); err != nil {
		return types.DocumentLockResponse{}, err
	}
	scope := tenant.FromContext(ctx)
	if scope.TenantID == "" || scope.UserID == "" {
		return types.DocumentLockResponse{}, apperr.Unauthorized("a tenant user is required")
	}
	if strings.TrimSpace(scope.CompanyID) == "" {
		return types.DocumentLockResponse{}, apperr.Forbidden("a company scope is required")
	}
	docID := strings.TrimSpace(req.DocumentID)
	if err := s.verifyDocumentLockTarget(ctx, scope, req.DocumentType, docID); err != nil {
		return types.DocumentLockResponse{}, err
	}
	lock := documentLock{tenantID: scope.TenantID, docType: req.DocumentType, docID: docID}
	ttl := req.TTL()

	switch req.Action {
	case types.DocumentLockActionLock:
		return s.lockDocument(ctx, lock, scope.UserID, ttl)
	case types.DocumentLockActionRefresh:
		return s.refreshDocumentLock(ctx, lock, scope.UserID, ttl)
	case types.DocumentLockActionUnlock:
		return s.unlockDocument(ctx, lock, scope.UserID)
	default: // types.DocumentLockActionCheck
		return s.currentDocumentLock(ctx, lock)
	}
}

// verifyDocumentLockTarget ensures the target document exists, is not deleted,
// and belongs to the caller's (tenant_id, company_id) scope before any lock
// read or mutation. This prevents cross-company lock inspection or hijacking
// within a multi-company tenant while respecting module suite boundaries by
// reading via CRUD instead of raw cross-suite SQL.
func (s *DefaultService) verifyDocumentLockTarget(ctx context.Context, scope tenant.Scope, docType, docID string) error {
	var (
		doc map[string]any
		err error
	)
	if svc := crud.Get(docType); svc != nil {
		doc, err = svc.Get(ctx, docID)
	} else if s.CompositeService != nil && s.Repo() != nil {
		doc, err = s.Repo().Get(ctx, docType, docID)
	} else {
		return apperr.NotFound(docType, docID)
	}
	if err != nil {
		return err
	}
	if doc == nil || doc["deleted_at"] != nil {
		return apperr.NotFound(docType, docID)
	}
	if docTenant := strings.TrimSpace(conv.AsString(doc["tenant_id"])); docTenant != "" && docTenant != scope.TenantID {
		return apperr.NotFound(docType, docID)
	}
	docCompany := strings.TrimSpace(conv.AsString(doc["company_id"]))
	if docCompany != "" && docCompany != scope.CompanyID {
		return apperr.NotFound(docType, docID)
	}
	return nil
}

type documentLock struct {
	tenantID, docType, docID string
}

func (l documentLock) response() types.DocumentLockResponse {
	return types.DocumentLockResponse{DocumentType: l.docType, DocumentID: l.docID}
}

// lockDocument takes the lock when it is free, expired, or already held by
// userID; otherwise it reports the current holder with Locked=false.
func (s *DefaultService) lockDocument(ctx context.Context, l documentLock, userID string, ttl time.Duration) (types.DocumentLockResponse, error) {
	out := l.response()
	err := s.dbPool.QueryRow(ctx, `
INSERT INTO document_locks (tenant_id, document_type, document_id, locked_by, locked_at, expires_at)
VALUES ($1, $2, $3, $4, now(), now() + $5::interval)
ON CONFLICT (tenant_id, document_type, document_id) DO UPDATE
   SET locked_by = EXCLUDED.locked_by,
       locked_at = CASE WHEN document_locks.locked_by = EXCLUDED.locked_by AND document_locks.expires_at > now()
                        THEN document_locks.locked_at ELSE now() END,
       expires_at = EXCLUDED.expires_at
 WHERE document_locks.expires_at <= now() OR document_locks.locked_by = EXCLUDED.locked_by
RETURNING locked_by, locked_at, expires_at`,
		l.tenantID, l.docType, l.docID, userID, ttl,
	).Scan(&out.LockedBy, &out.LockedAt, &out.ExpiresAt)
	if err == nil {
		out.Locked = true
		return out, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	// Held by someone else.
	held, err := s.currentDocumentLock(ctx, l)
	if err != nil {
		return out, err
	}
	held.Locked = false
	held.Error = "document_already_locked"
	return held, nil
}

func (s *DefaultService) refreshDocumentLock(ctx context.Context, l documentLock, userID string, ttl time.Duration) (types.DocumentLockResponse, error) {
	out := l.response()
	err := s.dbPool.QueryRow(ctx, `
UPDATE document_locks
   SET expires_at = now() + $5::interval
 WHERE tenant_id = $1 AND document_type = $2 AND document_id = $3
   AND locked_by = $4 AND expires_at > now()
RETURNING locked_by, locked_at, expires_at`,
		l.tenantID, l.docType, l.docID, userID, ttl,
	).Scan(&out.LockedBy, &out.LockedAt, &out.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		// Not held by this user (never taken, expired, or someone else's).
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Locked = true
	return out, nil
}

// unlockDocument releases the caller's lock. Releasing a lock the caller does
// not hold changes nothing.
func (s *DefaultService) unlockDocument(ctx context.Context, l documentLock, userID string) (types.DocumentLockResponse, error) {
	_, err := s.dbPool.Exec(ctx, `
DELETE FROM document_locks
 WHERE tenant_id = $1 AND document_type = $2 AND document_id = $3 AND locked_by = $4`,
		l.tenantID, l.docType, l.docID, userID)
	if err != nil {
		return l.response(), err
	}
	return s.currentDocumentLock(ctx, l)
}

// currentDocumentLock reports the unexpired lock on a document, if any.
func (s *DefaultService) currentDocumentLock(ctx context.Context, l documentLock) (types.DocumentLockResponse, error) {
	out := l.response()
	err := s.dbPool.QueryRow(ctx, `
SELECT locked_by, locked_at, expires_at
  FROM document_locks
 WHERE tenant_id = $1 AND document_type = $2 AND document_id = $3 AND expires_at > now()`,
		l.tenantID, l.docType, l.docID,
	).Scan(&out.LockedBy, &out.LockedAt, &out.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Locked = true
	return out, nil
}
