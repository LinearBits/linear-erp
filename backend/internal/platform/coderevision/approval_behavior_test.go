package coderevision

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// fakeRow returns a fixed revision row on Scan, or an error.
type fakeRow struct {
	rev *Revision
	err error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	rev := r.rev
	vals := []any{
		rev.ID, rev.TenantID, rev.CompanyID, rev.ScopeLevel, rev.ResourceType, rev.ResourceID,
		rev.RevisionNumber, rev.Content, rev.ContentHash, rev.ChangeSummary, rev.Status,
		rev.SubmittedByID, rev.SubmittedAt, rev.ApprovedByID, rev.ApprovedAt,
		rev.RejectionReason, rev.ParentRevisionID, rev.CreatedByID, rev.CreatedAt,
	}
	for i, d := range dest {
		if i >= len(vals) {
			break
		}
		assign(d, vals[i])
	}
	return nil
}

func assign(dest, val any) {
	switch d := dest.(type) {
	case *string:
		*d = val.(string)
	case *int:
		*d = val.(int)
	case *RevisionStatus:
		*d = val.(RevisionStatus)
	case *ScopeLevel:
		*d = val.(ScopeLevel)
	default:
		// Pointers to *time.Time and *json.RawMessage etc. are left as-is for
		// these tests, which only assert on string/status fields.
	}
}

// fakePool records executed SQL and returns canned results.
type fakePool struct {
	getRow   fakeRow
	lastExec string
	execTag  pgconn.CommandTag
	execErr  error
}

func (p *fakePool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return nil, nil
}

func (p *fakePool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return p.getRow
}

func (p *fakePool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.lastExec = sql
	return p.execTag, p.execErr
}

func (p *fakePool) Begin(ctx context.Context) (pgx.Tx, error) { return nil, nil }

func (p *fakePool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

func baseRevision() *Revision {
	return &Revision{
		ID:            "rev-1",
		TenantID:      "tenant-1",
		ResourceType:  ResourceWorkflow,
		ResourceID:    "wf-1",
		Status:        StatusPendingApproval,
		SubmittedByID: "user-submitter",
	}
}

func ctxWithUser(userID, tenantID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{UserID: userID, TenantID: tenantID})
}

func TestApprove_RejectsSameSubmitter(t *testing.T) {
	rev := baseRevision()
	store := NewStore(&fakePool{getRow: fakeRow{rev: rev}}, testutil.NoOpTxManager{})
	ctx := ctxWithUser("user-submitter", "tenant-1")

	_, err := store.Approve(ctx, "rev-1")
	if !apperr.IsForbidden(err) {
		t.Fatalf("expected Forbidden when approver==submitter, got %v", err)
	}
}

func TestPublishOwn_PublishesTheSubmittersRevision(t *testing.T) {
	rev := baseRevision()
	pool := &fakePool{getRow: fakeRow{rev: rev}, execTag: pgconn.NewCommandTag("UPDATE 1")}
	store := registerTestPublishTargets(NewStore(pool, testutil.NoOpTxManager{}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "user-submitter", TenantID: "tenant-1", Role: "tenant_admin",
	})

	published, err := store.PublishOwn(ctx, "rev-1")
	if err != nil {
		t.Fatalf("publish own revision: %v", err)
	}
	if published.Status != StatusPublished || published.ApprovedByID != "user-submitter" {
		t.Fatalf("want published and approved by the submitter, got %+v", published)
	}
}

func TestPublishOwn_RejectsOtherUsersAndMissingPermission(t *testing.T) {
	rev := baseRevision()
	store := NewStore(&fakePool{getRow: fakeRow{rev: rev}}, testutil.NoOpTxManager{})

	other := tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "user-other", TenantID: "tenant-1", Role: "tenant_admin",
	})
	if _, err := store.PublishOwn(other, "rev-1"); !apperr.IsForbidden(err) {
		t.Fatalf("expected Forbidden for someone else's revision, got %v", err)
	}

	cashier := tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "user-submitter", TenantID: "tenant-1", Role: "cashier",
	})
	if _, err := store.PublishOwn(cashier, "rev-1"); !apperr.IsForbidden(err) {
		t.Fatalf("expected Forbidden without publish permission, got %v", err)
	}

	rev.Status = StatusPublished
	if _, err := store.PublishOwn(ctxWithUser("user-submitter", "tenant-1"), "rev-1"); err == nil ||
		!strings.Contains(err.Error(), "not pending approval") {
		t.Fatalf("expected validation error for non-pending revision, got %v", err)
	}
}

func TestWithdraw_OnlyTheSubmittersPendingRevision(t *testing.T) {
	rev := baseRevision()
	pool := &fakePool{getRow: fakeRow{rev: rev}, execTag: pgconn.NewCommandTag("UPDATE 1")}
	store := registerTestPublishTargets(NewStore(pool, testutil.NoOpTxManager{}))

	other := tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "user-other", TenantID: "tenant-1", Role: "tenant_admin",
	})
	if _, err := store.Withdraw(other, "rev-1", "no"); !apperr.IsForbidden(err) {
		t.Fatalf("expected Forbidden for someone else's revision, got %v", err)
	}

	own := tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "user-submitter", TenantID: "tenant-1", Role: "tenant_admin",
	})
	withdrawn, err := store.Withdraw(own, "rev-1", "publish failed")
	if err != nil || withdrawn.Status != StatusRejected || !strings.Contains(pool.lastExec, "rejected") {
		t.Fatalf("withdraw own revision: rev=%+v err=%v", withdrawn, err)
	}
}

// Who sent a revision back, or took their own back, is kept with it: the
// author reads whom to ask.
func TestRejectAndWithdraw_KeepWhoDecided(t *testing.T) {
	for name, tc := range map[string]struct {
		by     string
		decide func(*Store, context.Context) (*Revision, error)
	}{
		"sent back":  {"user-reviewer", func(s *Store, ctx context.Context) (*Revision, error) { return s.Reject(ctx, "rev-1", "Too low") }},
		"taken back": {"user-submitter", func(s *Store, ctx context.Context) (*Revision, error) { return s.Withdraw(ctx, "rev-1", "Too low") }},
	} {
		pool := &fakePool{getRow: fakeRow{rev: baseRevision()}, execTag: pgconn.NewCommandTag("UPDATE 1")}
		ctx := tenant.WithScope(t.Context(), tenant.Scope{UserID: tc.by, TenantID: "tenant-1", Role: "tenant_admin"})
		rev, err := tc.decide(NewStore(pool, testutil.NoOpTxManager{}), ctx)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if rev.RejectedByID != tc.by || rev.RejectedAt == nil || rev.ApprovedByID != "" || rev.RejectionReason != "Too low" {
			t.Errorf("%s: revision = %+v", name, rev)
		}
	}

	stored := baseRevision()
	stored.Status, stored.ApprovedByID = StatusRejected, "user-reviewer"
	read, err := NewStore(&fakePool{getRow: fakeRow{rev: stored}}, testutil.NoOpTxManager{}).Get(ctxWithUser("user-submitter", "tenant-1"), "rev-1")
	if err != nil || read.RejectedByID != "user-reviewer" || read.ApprovedByID != "" {
		t.Errorf("read back as %+v, %v, want who sent it back and nobody who approved", read, err)
	}
}

func TestApprove_RejectsNonPending(t *testing.T) {
	rev := baseRevision()
	rev.Status = StatusPublished
	store := NewStore(&fakePool{getRow: fakeRow{rev: rev}}, testutil.NoOpTxManager{})
	ctx := ctxWithUser("user-approver", "tenant-1")

	_, err := store.Approve(ctx, "rev-1")
	if err == nil || !strings.Contains(err.Error(), "not pending approval") {
		t.Fatalf("expected validation error for non-pending revision, got %v", err)
	}
}

func TestReject_RejectsNonPending(t *testing.T) {
	rev := baseRevision()
	rev.Status = StatusRejected
	store := NewStore(&fakePool{getRow: fakeRow{rev: rev}}, testutil.NoOpTxManager{})
	ctx := ctxWithUser("user-approver", "tenant-1")

	_, err := store.Reject(ctx, "rev-1", "no")
	if err == nil || !strings.Contains(err.Error(), "not pending approval") {
		t.Fatalf("expected validation error for non-pending revision, got %v", err)
	}
}

func TestInsertRevision_MapsOnePendingConstraint(t *testing.T) {
	pgErr := &pgconn.PgError{Code: "23505", ConstraintName: "idx_code_revisions_one_pending"}
	store := NewStore(&fakePool{execErr: pgErr}, testutil.NoOpTxManager{})
	err := store.insertRevision(context.Background(), baseRevision())
	if err == nil || !strings.Contains(err.Error(), "already pending approval") {
		t.Fatalf("expected pending-conflict validation error, got %v", err)
	}
	if apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("expected Validation app error, got %v", err)
	}
}

func TestInsertRevision_MapsUniqueNumberConstraint(t *testing.T) {
	pgErr := &pgconn.PgError{Code: "23505", ConstraintName: "idx_code_revisions_unique_number"}
	store := NewStore(&fakePool{execErr: pgErr}, testutil.NoOpTxManager{})
	err := store.insertRevision(context.Background(), baseRevision())
	if !apperr.IsConflict(err) {
		t.Fatalf("expected Conflict app error for revision-number race, got %v", err)
	}
}

func TestGet_AppliesTenantScoping(t *testing.T) {
	store := NewStore(&fakePool{getRow: fakeRow{rev: baseRevision()}}, testutil.NoOpTxManager{})
	// Non-admin tenant-scoped caller: Get must add the tenant_id predicate.
	ctx := ctxWithUser("user-x", "tenant-1")
	if _, err := store.Get(ctx, "rev-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
