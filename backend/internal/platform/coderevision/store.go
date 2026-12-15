package coderevision

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func logRevisionFailure(ctx context.Context, event, location, step, resourceType, resourceID string, err error) {
	logging.InfraEvent(
		ctx, slog.LevelError, event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, location),
		slog.String(logging.FieldFailureStep, step),
		slog.String("resource_type", resourceType),
		slog.String("resource_id", resourceID),
	)
}

// Store persists and lists code revisions.
type Store struct {
	pool  db.Pool
	txMgr db.TxManager
	authz plugincaps.AuthorizationPort
}

// NewStore returns a Store over pool that runs each multi-statement mutation
// in one transaction of txMgr.
func NewStore(pool db.Pool, txMgr db.TxManager) *Store {
	return &Store{pool: pool, txMgr: txMgr}
}

// WithAuthz injects the AuthorizationPort used for submit/approve/view gating.
// When not called, the Store falls back to authcoreAuthorizationPort (the
// package's own default engine) so existing callers keep working unchanged.
func (s *Store) WithAuthz(authz plugincaps.AuthorizationPort) *Store {
	s.authz = authz
	return s
}

func (s *Store) authorizationPort() plugincaps.AuthorizationPort {
	if s.authz != nil {
		return s.authz
	}
	return defaultAuthorizationPort
}

func (s *Store) querier(ctx context.Context) db.DBTX {
	return db.Querier(ctx, s.pool)
}

// withTx runs fn inside a DB transaction so that supersede + status +
// resource-pointer updates commit atomically.
func (s *Store) withTx(ctx context.Context, fn func(context.Context) error) error {
	return s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return fn(txCtx)
	})
}

// RunInTx runs fn inside a single DB transaction. Repository calls that use
// db.Querier join the transaction via the context.
func (s *Store) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return s.withTx(ctx, fn)
}

func (s *Store) insertRevision(ctx context.Context, rev *Revision) error {
	const insertQ = `INSERT INTO code_revisions
		(id, tenant_id, company_id, scope_level, resource_type, resource_id, revision_number,
		 content, content_hash, change_summary, status, submitted_by_id, submitted_at,
		 approved_by_id, approved_at, rejection_reason, parent_revision_id, created_by_id, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`
	_, err := s.querier(ctx).Exec(ctx, insertQ,
		rev.ID, nullableScopeID(rev.TenantID), nullableScopeID(rev.CompanyID), string(rev.ScopeLevel),
		rev.ResourceType, rev.ResourceID, rev.RevisionNumber,
		rev.Content, rev.ContentHash, nullable(rev.ChangeSummary), string(rev.Status),
		nullable(rev.SubmittedByID), rev.SubmittedAt,
		nullable(rev.ApprovedByID), rev.ApprovedAt, nullable(rev.RejectionReason),
		nullable(rev.ParentRevisionID), nullable(rev.CreatedByID), rev.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			switch pgErr.ConstraintName {
			case "idx_code_revisions_one_pending":
				return apperr.Validation("a revision is already pending approval for this resource")
			case "idx_code_revisions_unique_number", "code_revisions_tenant_id_company_id_resource_type_resource__key":
				return apperr.Conflict("revision number conflict, please retry")
			}
		}
		logRevisionFailure(ctx, "coderevision.insert_failed", "coderevision.Store.insertRevision", "insert", rev.ResourceType, rev.ResourceID, err)
		return fmt.Errorf("insert revision: %w", err)
	}
	return nil
}

// setPublishedRevision flips the resource's published pointer. Scope (tenantID,
// companyID) is passed explicitly by the caller from the REVISION's own scope —
// never re-derived from tenant.FromContext — so a cross-company approver cannot
// run the UPDATE against their own company and silently match zero rows. Every
// UPDATE is checked for rows-affected so a missed pointer update aborts (rolls
// back) the surrounding transaction instead of committing an inconsistent
// "published" state.
func (s *Store) setPublishedRevision(ctx context.Context, resourceType, resourceID, revisionID, tenantID, companyID string) error {
	// What this writes changes what a rule runs: an evaluation later in the
	// same operation must read it again.
	defer rulecache.Forget(ctx)
	exec := func(q string, args ...any) error {
		tag, err := s.querier(ctx).Exec(ctx, q, args...)
		if err != nil {
			logRevisionFailure(ctx, "coderevision.set_published_failed", "coderevision.Store.setPublishedRevision", "exec", resourceType, resourceID, err)
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.NotFoundMsg("published resource not found for revision (scope mismatch or soft-deleted)")
		}
		return nil
	}
	switch resourceType {
	case ResourceLogic:
		// A logic rule keeps a workflows row only when it has a graph or entity
		// links; decision-table-only rules have none, and the revision itself
		// records what is live. So zero rows is not a scope mismatch here.
		const q = `UPDATE workflows SET published_revision_id = $1, logic_status = 'published', updated_at = NOW()
			WHERE logic_key = $2 AND kind = 'logic' AND tenant_id = $3 AND company_id = $4 AND deleted_at IS NULL`
		if _, err := s.querier(ctx).Exec(ctx, q, revisionID, resourceID, tenantID, companyID); err != nil {
			logRevisionFailure(ctx, "coderevision.set_published_failed", "coderevision.Store.setPublishedRevision", "exec", resourceType, resourceID, err)
			return err
		}
		return nil
	case ResourcePlatformLogicTemplate:
		const q = `UPDATE platform_logic_templates SET published_revision_id = $1, draft_status = 'published', status = 'published', updated_at = NOW()
			WHERE id = $2 AND deleted_at IS NULL`
		return exec(q, revisionID, resourceID)
	case ResourcePlatformWorkflowTemplate:
		const q = `UPDATE platform_workflow_templates SET published_revision_id = $1, draft_status = 'published', status = 'published', updated_at = NOW()
			WHERE id = $2 AND deleted_at IS NULL`
		return exec(q, revisionID, resourceID)
	case ResourceTenantLogicTemplate:
		const q = `UPDATE tenant_logic_templates SET published_revision_id = $1, draft_status = 'published', status = 'published', updated_at = NOW()
			WHERE id = $2 AND tenant_id = $3 AND deleted_at IS NULL`
		return exec(q, revisionID, resourceID, tenantID)
	case ResourceTenantWorkflowTemplate:
		const q = `UPDATE tenant_workflow_templates SET published_revision_id = $1, draft_status = 'published', status = 'published', updated_at = NOW()
			WHERE id = $2 AND tenant_id = $3 AND deleted_at IS NULL`
		return exec(q, revisionID, resourceID, tenantID)
	case ResourceFeatureFlagBundle:
		if resourceID == "platform" {
			const q = `UPDATE platform_feature_flag_bundles SET published_revision_id = $1, draft_status = 'published', updated_at = NOW() WHERE id = 'platform'`
			return exec(q, revisionID)
		}
		// Non-platform feature-flag bundles have no resource pointer to update.
		return nil
	case ResourcePluginSettings:
		const q = `UPDATE tenant_plugin_settings SET published_revision_id = $1, draft_status = 'published', updated_at = NOW()
			WHERE id = $2 AND tenant_id = $3`
		return exec(q, revisionID, resourceID, tenantID)
	default:
		table, ok := resourceTable(resourceType)
		if !ok {
			return fmt.Errorf("unknown resource type %q", resourceType)
		}
		q := fmt.Sprintf(`UPDATE %s SET published_revision_id = $1, draft_status = 'published', updated_at = NOW()
			WHERE id = $2 AND tenant_id = $3 AND company_id = $4`, table)
		return exec(q, revisionID, resourceID, tenantID, companyID)
	}
}

func (s *Store) nextRevisionNumber(ctx context.Context, sk scopeKey) (int, error) {
	const q = `SELECT COALESCE(MAX(revision_number), 0) + 1 FROM code_revisions
		WHERE COALESCE(tenant_id::text,'') = COALESCE($1::text,'')
		  AND COALESCE(company_id,'') = COALESCE($2::text,'')
		  AND resource_type = $3 AND resource_id = $4`
	var n int
	err := s.querier(ctx).QueryRow(ctx, q, nullableScopeID(sk.TenantID), nullableScopeID(sk.CompanyID), sk.ResourceType, sk.ResourceID).Scan(&n)
	if err != nil {
		logRevisionFailure(ctx, "coderevision.next_revision_number_failed", "coderevision.Store.nextRevisionNumber", "query", sk.ResourceType, sk.ResourceID, err)
	}
	return n, err
}

func (s *Store) supersedePublished(ctx context.Context, sk scopeKey) error {
	// What this writes changes what a rule runs: an evaluation later in the
	// same operation must read it again.
	defer rulecache.Forget(ctx)
	const q = `UPDATE code_revisions SET status = 'superseded'
		WHERE COALESCE(tenant_id::text,'') = COALESCE($1::text,'')
		  AND COALESCE(company_id,'') = COALESCE($2::text,'')
		  AND resource_type = $3 AND resource_id = $4 AND status = 'published'`
	_, err := s.querier(ctx).Exec(ctx, q, nullableScopeID(sk.TenantID), nullableScopeID(sk.CompanyID), sk.ResourceType, sk.ResourceID)
	if err != nil {
		logRevisionFailure(ctx, "coderevision.supersede_published_failed", "coderevision.Store.supersedePublished", "exec", sk.ResourceType, sk.ResourceID, err)
	}
	return err
}

// List returns revisions for a resource, newest first.
func (s *Store) List(ctx context.Context, resourceType, resourceID string, limit int) ([]Revision, error) {
	return s.ListWithOptions(ctx, resourceType, resourceID, ListOptions{Limit: limit})
}

// ListWithOptions returns revisions with optional status filter.
func (s *Store) ListWithOptions(ctx context.Context, resourceType, resourceID string, opts ListOptions) ([]Revision, error) {
	limit := revisionListLimit(opts.Limit)
	sk := scopeForResource(ctx, resourceType, resourceID)
	q := `SELECT id, COALESCE(tenant_id::text,''), COALESCE(company_id,''), scope_level, resource_type, resource_id,
		revision_number, content, content_hash, COALESCE(change_summary,''), status,
		COALESCE(submitted_by_id,''), submitted_at, COALESCE(approved_by_id,''), approved_at,
		COALESCE(rejection_reason,''), COALESCE(parent_revision_id,''), COALESCE(created_by_id,''), created_at
		FROM code_revisions
		WHERE COALESCE(tenant_id::text,'') = COALESCE($1::text,'')
		  AND COALESCE(company_id,'') = COALESCE($2::text,'')
		  AND resource_type = $3 AND resource_id = $4`
	args := []any{nullableScopeID(sk.TenantID), nullableScopeID(sk.CompanyID), sk.ResourceType, sk.ResourceID}
	argN := 5
	q, args, argN = appendRevisionStatusFilter(q, args, argN, opts)
	q += fmt.Sprintf(` ORDER BY revision_number DESC LIMIT $%d`, argN)
	args = append(args, limit)

	rows, err := s.querier(ctx).Query(ctx, q, args...)
	if err != nil {
		logRevisionFailure(ctx, "coderevision.list_failed", "coderevision.Store.List", "query", sk.ResourceType, sk.ResourceID, err)
		return nil, err
	}
	defer rows.Close()
	return scanRevisionRows(ctx, rows)
}

// ListPending returns all pending_approval revisions in the current scope (tenant/company).
func (s *Store) ListPending(ctx context.Context, resourceType string, limit int) ([]Revision, error) {
	limit = revisionListLimit(limit)
	scope := tenant.FromContext(ctx)
	const q = `SELECT id, COALESCE(tenant_id::text,''), COALESCE(company_id,''), scope_level, resource_type, resource_id,
		revision_number, content, content_hash, COALESCE(change_summary,''), status,
		COALESCE(submitted_by_id,''), submitted_at, COALESCE(approved_by_id,''), approved_at,
		COALESCE(rejection_reason,''), COALESCE(parent_revision_id,''), COALESCE(created_by_id,''), created_at
		FROM code_revisions
		WHERE status = 'pending_approval'
		  AND ($1 = '' OR COALESCE(tenant_id::text,'') = $1)
		  AND ($2 = '' OR COALESCE(company_id,'') = $2)
		  AND ($3 = '' OR resource_type = $3)
		ORDER BY submitted_at DESC NULLS LAST LIMIT $4`
	rows, err := s.querier(ctx).Query(ctx, q, scope.TenantID, scope.CompanyID, resourceType, limit)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "coderevision.list_pending_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "coderevision.Store.ListPending"),
			slog.String(logging.FieldFailureStep, "query"),
			slog.String("resource_type", resourceType),
		)
		return nil, err
	}
	defer rows.Close()
	return scanRevisionRows(ctx, rows)
}

// Get returns a single revision by id, scoped to tenant context when set.
func (s *Store) Get(ctx context.Context, id string) (*Revision, error) {
	scope := tenant.FromContext(ctx)
	q := `SELECT id, COALESCE(tenant_id::text,''), COALESCE(company_id,''), scope_level, resource_type, resource_id,
		revision_number, content, content_hash, COALESCE(change_summary,''), status,
		COALESCE(submitted_by_id,''), submitted_at, COALESCE(approved_by_id,''), approved_at,
		COALESCE(rejection_reason,''), COALESCE(parent_revision_id,''), COALESCE(created_by_id,''), created_at
		FROM code_revisions WHERE id = $1`
	args := []any{id}
	if scope.TenantID != "" && !scope.IsSuperAdmin() && !scope.IsSetupAdmin() {
		q += ` AND COALESCE(tenant_id::text,'') = $2`
		args = append(args, scope.TenantID)
	}
	var r Revision
	var submittedAt, approvedAt *time.Time
	err := s.querier(ctx).QueryRow(ctx, q, args...).Scan(
		&r.ID, &r.TenantID, &r.CompanyID, &r.ScopeLevel, &r.ResourceType, &r.ResourceID,
		&r.RevisionNumber, &r.Content, &r.ContentHash, &r.ChangeSummary, &r.Status,
		&r.SubmittedByID, &submittedAt, &r.ApprovedByID, &approvedAt,
		&r.RejectionReason, &r.ParentRevisionID, &r.CreatedByID, &r.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFoundMsg("code revision not found")
	}
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "coderevision.get_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "coderevision.Store.Get"),
			slog.String(logging.FieldFailureStep, "query"),
			slog.String("revision_id", id),
		)
		return nil, err
	}
	r.SubmittedAt = submittedAt
	r.ApprovedAt = approvedAt
	return &r, nil
}
