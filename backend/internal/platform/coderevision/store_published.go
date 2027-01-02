package coderevision

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PublishedRef identifies the revision a resource currently has live.
type PublishedRef struct {
	ID             string
	RevisionNumber int
	ContentHash    string
	ApprovedAt     *time.Time
}

// GetScoped returns a revision the caller's company may act on. Get filters by
// tenant only, so a company-scoped revision of a sibling company is reported
// as not found here.
func (s *Store) GetScoped(ctx context.Context, id string) (*Revision, error) {
	rev, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := ensureCompanyScope(ctx, rev); err != nil {
		return nil, err
	}
	return rev, nil
}

// CompanyContents reads only the content and resource identity of the specified
// revisions. The caller checks each resource against its visible records.
func (s *Store) CompanyContents(ctx context.Context, ids []string) (map[string]*Revision, error) {
	scope := tenant.FromContext(ctx)
	if len(ids) == 0 || scope.TenantID == "" || scope.CompanyID == "" {
		return nil, nil
	}
	const q = `SELECT id, resource_type, resource_id, content FROM code_revisions
		WHERE tenant_id = $1 AND company_id = $2 AND id = ANY($3::text[])`
	const event = "coderevision.company_contents_failed"
	const location = "coderevision.Store.CompanyContents"
	rows, err := s.querier(ctx).Query(ctx, q, scope.TenantID, scope.CompanyID, ids)
	if err != nil {
		logRevisionFailure(ctx, event, location, "query", "", "", err)
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]*Revision, len(ids))
	for rows.Next() {
		var rev Revision
		if err := rows.Scan(&rev.ID, &rev.ResourceType, &rev.ResourceID, &rev.Content); err != nil {
			logRevisionFailure(ctx, event, location, "scan", "", "", err)
			return nil, err
		}
		out[rev.ID] = &rev
	}
	if err := rows.Err(); err != nil {
		logRevisionFailure(ctx, event, location, "rows_err", "", "", err)
		return nil, err
	}
	return out, nil
}

// PublishedRef returns the live revision of a resource in the caller's scope.
// The second result is false when nothing is published.
func (s *Store) PublishedRef(ctx context.Context, resourceType, resourceID string) (PublishedRef, bool, error) {
	sk := scopeForResource(ctx, resourceType, resourceID)
	const q = `SELECT id, revision_number, content_hash, approved_at FROM code_revisions
		WHERE COALESCE(tenant_id::text,'') = COALESCE($1::text,'')
		  AND COALESCE(company_id,'') = COALESCE($2::text,'')
		  AND resource_type = $3 AND resource_id = $4 AND status = 'published'
		ORDER BY revision_number DESC LIMIT 1`
	var ref PublishedRef
	err := s.querier(ctx).QueryRow(ctx, q,
		nullableScopeID(sk.TenantID), nullableScopeID(sk.CompanyID), sk.ResourceType, sk.ResourceID,
	).Scan(&ref.ID, &ref.RevisionNumber, &ref.ContentHash, &ref.ApprovedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublishedRef{}, false, nil
	}
	if err != nil {
		logRevisionFailure(ctx, "coderevision.published_ref_failed", "coderevision.Store.PublishedRef", "query", resourceType, resourceID, err)
		return PublishedRef{}, false, err
	}
	return ref, true, nil
}

// ListPublishedRefs returns the live revision of every resource of one type in
// the caller's scope, keyed by resource id.
func (s *Store) ListPublishedRefs(ctx context.Context, resourceType string) (map[string]PublishedRef, error) {
	sk := scopeForResource(ctx, resourceType, "")
	const q = `SELECT resource_id, id, revision_number, content_hash, approved_at FROM code_revisions
		WHERE COALESCE(tenant_id::text,'') = COALESCE($1::text,'')
		  AND COALESCE(company_id,'') = COALESCE($2::text,'')
		  AND resource_type = $3 AND status = 'published'
		ORDER BY revision_number`
	rows, err := s.querier(ctx).Query(ctx, q, nullableScopeID(sk.TenantID), nullableScopeID(sk.CompanyID), resourceType)
	if err != nil {
		logRevisionFailure(ctx, "coderevision.list_published_refs_failed", "coderevision.Store.ListPublishedRefs", "query", resourceType, "", err)
		return nil, err
	}
	defer rows.Close()
	out := map[string]PublishedRef{}
	for rows.Next() {
		var resourceID string
		var ref PublishedRef
		if err := rows.Scan(&resourceID, &ref.ID, &ref.RevisionNumber, &ref.ContentHash, &ref.ApprovedAt); err != nil {
			logRevisionFailure(ctx, "coderevision.list_published_refs_failed", "coderevision.Store.ListPublishedRefs", "scan", resourceType, "", err)
			return nil, err
		}
		// Ordered by revision number, so the newest published row wins.
		out[resourceID] = ref
	}
	if err := rows.Err(); err != nil {
		logRevisionFailure(ctx, "coderevision.list_published_refs_failed", "coderevision.Store.ListPublishedRefs", "rows_err", resourceType, "", err)
		return nil, err
	}
	return out, nil
}

// FindPublishedContaining returns the live revision of the given type whose
// content contains fragment (JSONB containment), in the caller's scope. It
// answers "which published rule ships this table" without knowing the
// resource id.
func (s *Store) FindPublishedContaining(ctx context.Context, resourceType string, fragment json.RawMessage) (PublishedRef, bool, error) {
	sk := scopeForResource(ctx, resourceType, "")
	const q = `SELECT id, revision_number, content_hash, approved_at FROM code_revisions
		WHERE COALESCE(tenant_id::text,'') = COALESCE($1::text,'')
		  AND COALESCE(company_id,'') = COALESCE($2::text,'')
		  AND resource_type = $3 AND status = 'published' AND content @> $4::jsonb
		ORDER BY revision_number DESC LIMIT 1`
	var ref PublishedRef
	err := s.querier(ctx).QueryRow(ctx, q,
		nullableScopeID(sk.TenantID), nullableScopeID(sk.CompanyID), resourceType, []byte(fragment),
	).Scan(&ref.ID, &ref.RevisionNumber, &ref.ContentHash, &ref.ApprovedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublishedRef{}, false, nil
	}
	if err != nil {
		logRevisionFailure(ctx, "coderevision.find_published_failed", "coderevision.Store.FindPublishedContaining", "query", resourceType, "", err)
		return PublishedRef{}, false, err
	}
	return ref, true, nil
}

// PendingRevisionID returns the id of the revision awaiting approval for a
// resource in the caller's scope, or "" when none is pending.
func (s *Store) PendingRevisionID(ctx context.Context, resourceType, resourceID string) (string, error) {
	sk := scopeForResource(ctx, resourceType, resourceID)
	const q = `SELECT id FROM code_revisions
		WHERE COALESCE(tenant_id::text,'') = COALESCE($1::text,'')
		  AND COALESCE(company_id,'') = COALESCE($2::text,'')
		  AND resource_type = $3 AND resource_id = $4 AND status = 'pending_approval'
		ORDER BY revision_number DESC LIMIT 1`
	var id string
	err := s.querier(ctx).QueryRow(ctx, q,
		nullableScopeID(sk.TenantID), nullableScopeID(sk.CompanyID), sk.ResourceType, sk.ResourceID,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		logRevisionFailure(ctx, "coderevision.pending_revision_failed", "coderevision.Store.PendingRevisionID", "query", resourceType, resourceID, err)
		return "", err
	}
	return id, nil
}

// LockResource serializes writers of one resource in the caller's scope until
// the surrounding transaction ends. It must run inside a transaction.
func (s *Store) LockResource(ctx context.Context, resourceType, resourceID string) error {
	scope := tenant.FromContext(ctx)
	return AcquireResourceLock(ctx, s.querier(ctx), scope.TenantID, scope.CompanyID, resourceType, resourceID)
}

// AcquireResourceLock takes a transaction-scoped advisory lock for one
// resource of one company. Read-then-write sequences on tables without a
// unique key (first save of a company override) take it before reading.
func AcquireResourceLock(ctx context.Context, q db.DBTX, tenantID, companyID, resourceType, resourceID string) error {
	const lockQ = `SELECT pg_advisory_xact_lock(hashtextextended(
		'code-resource:' || $1::text || ':' || $2::text || ':' || $3::text || ':' || $4::text, 0))`
	if _, err := q.Exec(ctx, lockQ, tenantID, companyID, resourceType, resourceID); err != nil {
		logRevisionFailure(ctx, "coderevision.lock_resource_failed", "coderevision.AcquireResourceLock", "exec", resourceType, resourceID, err)
		return err
	}
	return nil
}

// lockLiveSlot serializes, until the transaction ends, every write that
// changes which revision of one scoped resource is live; without it a
// supersede misses a revision another transaction is publishing and both stay
// published. The advisory key is the one AcquireResourceLock takes, so module
// writers holding it are serialized too. At REPEATABLE READ (the pools'
// default) the snapshot predates the lock, so the waiter would still read the
// slot as it was before the writer it waited for. Every writer therefore also
// rewrites the slot's first revision: one whose snapshot predates another's
// commit fails that update with a serialization failure (40001), and its
// transaction is retried with a fresh snapshot.
func (s *Store) lockLiveSlot(ctx context.Context, sk scopeKey) error {
	q := s.querier(ctx)
	if err := AcquireResourceLock(ctx, q, sk.TenantID, sk.CompanyID, sk.ResourceType, sk.ResourceID); err != nil {
		return err
	}
	const touchQ = `UPDATE code_revisions SET status = status
		WHERE id = (SELECT id FROM code_revisions
			WHERE COALESCE(tenant_id::text,'') = COALESCE($1::text,'')
			  AND COALESCE(company_id,'') = COALESCE($2::text,'')
			  AND resource_type = $3 AND resource_id = $4
			ORDER BY revision_number LIMIT 1)`
	if _, err := q.Exec(ctx, touchQ, nullableScopeID(sk.TenantID), nullableScopeID(sk.CompanyID), sk.ResourceType, sk.ResourceID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "40001" {
			return err
		}
		logRevisionFailure(ctx, "coderevision.lock_live_slot_failed", "coderevision.Store.lockLiveSlot", "touch_first_revision", sk.ResourceType, sk.ResourceID, err)
		return err
	}
	return nil
}
