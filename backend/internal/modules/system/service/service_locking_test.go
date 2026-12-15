package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type lockTestPool struct {
	lockQueries int
}

func (p *lockTestPool) Begin(context.Context) (pgx.Tx, error) { return nil, nil }
func (p *lockTestPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, nil
}
func (p *lockTestPool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "document_locks") {
		p.lockQueries++
	}
	return pgconn.CommandTag{}, nil
}
func (p *lockTestPool) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (p *lockTestPool) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	p.lockQueries++
	now := time.Now()
	exp := now.Add(5 * time.Minute)
	return lockRow{lockedBy: "alice", lockedAt: now, expiresAt: exp}
}

type lockRow struct {
	lockedBy  string
	lockedAt  time.Time
	expiresAt time.Time
}

func (r lockRow) Scan(dest ...any) error {
	*(dest[0].(*string)) = r.lockedBy
	if p, ok := dest[1].(**time.Time); ok {
		t := r.lockedAt
		*p = &t
	}
	if p, ok := dest[2].(**time.Time); ok {
		t := r.expiresAt
		*p = &t
	}
	return nil
}

var _ db.Pool = (*lockTestPool)(nil)

type stubDocCRUDService struct {
	crud.Service
	rows map[string]map[string]any
}

func (s *stubDocCRUDService) Get(_ context.Context, id string) (map[string]any, error) {
	row, ok := s.rows[id]
	if !ok {
		return nil, apperr.NotFound("Document", id)
	}
	return row, nil
}

func TestDocumentLocking_RejectsCrossCompanyAndMissingDocument_RepoFallback(t *testing.T) {
	orig := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(crud.NewServiceRegistry())
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(orig) })

	repo := testutil.NewMockEntityRepository()
	companyACtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "alice"})
	if _, err := repo.Create(companyACtx, "Document", map[string]any{
		"id":         "doc-1",
		"tenant_id":  "t1",
		"company_id": "c1",
		"title":      "Company A Doc",
	}); err != nil {
		t.Fatalf("seed document: %v", err)
	}

	pool := &lockTestPool{}
	svc := &DefaultService{
		CompositeService: crud.NewCompositeService(
			crud.EntityConfigFor("AuditLog", "system"),
			crud.NewCRUDPort(repo),
			nil, nil, testutil.BusOutbox{}, testutil.NoOpTxManager{},
		),
		dbPool: pool,
	}

	// Missing company scope must be refused.
	noCompanyCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "eve"})
	if _, err := svc.DocumentLocking(noCompanyCtx, types.DocumentLockRequest{
		Action: types.DocumentLockActionCheck, DocumentType: "Document", DocumentID: "doc-1",
	}); apperr.HTTPStatus(err) != 403 {
		t.Fatalf("missing company scope: got %v, want 403", err)
	}

	// Company B cannot check, lock, refresh, or unlock Company A's document.
	companyBCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c2", UserID: "eve"})
	for _, action := range []string{
		types.DocumentLockActionCheck,
		types.DocumentLockActionLock,
		types.DocumentLockActionRefresh,
		types.DocumentLockActionUnlock,
	} {
		if _, err := svc.DocumentLocking(companyBCtx, types.DocumentLockRequest{
			Action: action, DocumentType: "Document", DocumentID: "doc-1",
		}); !apperr.IsNotFound(err) {
			t.Fatalf("company B %s on company A doc: got %v, want 404", action, err)
		}
	}
	if pool.lockQueries != 0 {
		t.Fatalf("document_locks must not be touched for unauthorized company; got %d queries", pool.lockQueries)
	}

	// Unwired service (neither CRUD registry nor repo) fails closed with 404.
	unwired := &DefaultService{dbPool: pool}
	if _, err := unwired.DocumentLocking(companyACtx, types.DocumentLockRequest{
		Action: types.DocumentLockActionLock, DocumentType: "Document", DocumentID: "doc-1",
	}); !apperr.IsNotFound(err) {
		t.Fatalf("unwired service should fail closed: got %v, want 404", err)
	}

	// Company A succeeds.
	res, err := svc.DocumentLocking(companyACtx, types.DocumentLockRequest{
		Action: types.DocumentLockActionLock, DocumentType: "Document", DocumentID: "doc-1",
	})
	if err != nil || !res.Locked {
		t.Fatalf("company A lock failed: res=%+v err=%v", res, err)
	}
}

func TestDocumentLocking_VerifiesCRUDDocumentCompanyOwnership(t *testing.T) {
	orig := crud.DefaultRegistry()
	reg := crud.NewServiceRegistry()
	reg.Register("Document", &stubDocCRUDService{
		rows: map[string]map[string]any{
			"doc-a":       {"id": "doc-a", "tenant_id": "t1", "company_id": "c1"},
			"doc-deleted": {"id": "doc-deleted", "tenant_id": "t1", "company_id": "c1", "deleted_at": time.Now()},
		},
	})
	crud.SetDefaultRegistryForTest(reg)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(orig) })

	pool := &lockTestPool{}
	svc := &DefaultService{dbPool: pool}

	// Company B trying to lock Company A's document even if CRUD returned it.
	companyBCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c2", UserID: "bob"})
	if _, err := svc.DocumentLocking(companyBCtx, types.DocumentLockRequest{
		Action: types.DocumentLockActionLock, DocumentType: "Document", DocumentID: "doc-a",
	}); !apperr.IsNotFound(err) {
		t.Fatalf("cross-company lock via CRUD: got %v, want 404", err)
	}

	// Soft-deleted document cannot be locked.
	companyACtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "alice"})
	if _, err := svc.DocumentLocking(companyACtx, types.DocumentLockRequest{
		Action: types.DocumentLockActionLock, DocumentType: "Document", DocumentID: "doc-deleted",
	}); !apperr.IsNotFound(err) {
		t.Fatalf("deleted document lock: got %v, want 404", err)
	}
	if pool.lockQueries != 0 {
		t.Fatalf("expected 0 lock queries on rejected docs, got %d", pool.lockQueries)
	}

	// Matching company document succeeds.
	res, err := svc.DocumentLocking(companyACtx, types.DocumentLockRequest{
		Action: types.DocumentLockActionLock, DocumentType: "Document", DocumentID: "doc-a",
	})
	if err != nil || !res.Locked {
		t.Fatalf("valid CRUD lock failed: res=%+v err=%v", res, err)
	}
}
