package coderevision

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// recordingPool captures the SQL and arguments of every statement.
type recordingPool struct {
	row      pgx.Row
	execSQL  []string
	execArgs [][]any
	rowSQL   string
	rowArgs  []any
}

func (p *recordingPool) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }

func (p *recordingPool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.rowSQL, p.rowArgs = sql, args
	return p.row
}

func (p *recordingPool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.execSQL = append(p.execSQL, sql)
	p.execArgs = append(p.execArgs, args)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (p *recordingPool) Begin(context.Context) (pgx.Tx, error) { return nil, nil }

func (p *recordingPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

type errRow struct{ err error }

func (r errRow) Scan(...any) error { return r.err }

func companyCtx(companyID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "user-1", TenantID: "tenant-1", CompanyID: companyID, Role: "tenant_admin",
	})
}

func TestGetScoped_HidesRevisionOfSiblingCompany(t *testing.T) {
	rev := baseRevision()
	rev.ResourceType = ResourceLogic
	rev.ScopeLevel = ScopeCompany
	rev.CompanyID = "company-b"
	store := NewStore(&fakePool{getRow: fakeRow{rev: rev}}, testutil.NoOpTxManager{})

	if _, err := store.GetScoped(companyCtx("company-a"), rev.ID); !apperr.IsNotFound(err) {
		t.Fatalf("a sibling company's revision must be not found, got %v", err)
	}
	got, err := store.GetScoped(companyCtx("company-b"), rev.ID)
	if err != nil || got.ID != rev.ID {
		t.Fatalf("owning company must read its revision: rev=%+v err=%v", got, err)
	}
}

func TestPublishedRef_ScopesToCallerCompanyAndPublishedStatus(t *testing.T) {
	pool := &recordingPool{row: errRow{err: pgx.ErrNoRows}}
	store := NewStore(pool, testutil.NoOpTxManager{})

	_, ok, err := store.PublishedRef(companyCtx("company-a"), ResourceLogic, "pricing.resolve")
	if err != nil || ok {
		t.Fatalf("no published row must be (false, nil), got ok=%v err=%v", ok, err)
	}
	if !strings.Contains(pool.rowSQL, "status = 'published'") {
		t.Fatalf("query must only read published revisions: %s", pool.rowSQL)
	}
	want := []any{"tenant-1", "company-a", ResourceLogic, "pricing.resolve"}
	for i, arg := range want {
		if pool.rowArgs[i] != arg {
			t.Fatalf("arg %d = %v, want %v", i, pool.rowArgs[i], arg)
		}
	}

	failing := NewStore(&recordingPool{row: errRow{err: errors.New("connection reset")}}, testutil.NoOpTxManager{})
	if _, _, err := failing.PublishedRef(companyCtx("company-a"), ResourceLogic, "pricing.resolve"); err == nil {
		t.Fatal("a query failure must not read as 'nothing published'")
	}
}

func TestPendingRevisionID_ScopesToCallerCompanyAndPendingStatus(t *testing.T) {
	pool := &recordingPool{row: errRow{err: pgx.ErrNoRows}}
	store := NewStore(pool, testutil.NoOpTxManager{})

	id, err := store.PendingRevisionID(companyCtx("company-a"), ResourceLogic, "pricing.resolve")
	if err != nil || id != "" {
		t.Fatalf("no pending row must be (\"\", nil), got id=%q err=%v", id, err)
	}
	if !strings.Contains(pool.rowSQL, "status = 'pending_approval'") {
		t.Fatalf("query must only read pending revisions: %s", pool.rowSQL)
	}
	want := []any{"tenant-1", "company-a", ResourceLogic, "pricing.resolve"}
	for i, arg := range want {
		if pool.rowArgs[i] != arg {
			t.Fatalf("arg %d = %v, want %v", i, pool.rowArgs[i], arg)
		}
	}

	failing := NewStore(&recordingPool{row: errRow{err: errors.New("connection reset")}}, testutil.NoOpTxManager{})
	if _, err := failing.PendingRevisionID(companyCtx("company-a"), ResourceLogic, "pricing.resolve"); err == nil {
		t.Fatal("a query failure must not read as 'nothing pending'")
	}
}

func TestLockResource_KeysOnScopeAndResource(t *testing.T) {
	pool := &recordingPool{}
	store := NewStore(pool, testutil.NoOpTxManager{})

	if err := store.LockResource(companyCtx("company-a"), ResourceLogic, "pricing.resolve"); err != nil {
		t.Fatal(err)
	}
	if len(pool.execSQL) != 1 || !strings.Contains(pool.execSQL[0], "pg_advisory_xact_lock") {
		t.Fatalf("expected an advisory transaction lock, got %v", pool.execSQL)
	}
	args := pool.execArgs[0]
	if args[0] != "tenant-1" || args[1] != "company-a" || args[2] != ResourceLogic || args[3] != "pricing.resolve" {
		t.Fatalf("lock key must cover tenant, company, type and id, got %v", args)
	}
}
