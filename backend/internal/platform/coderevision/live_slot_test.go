package coderevision

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// statementPool logs every statement in order, answers QueryRow calls from
// rows one per call, and serves open as the resource's open revisions.
type statementPool struct {
	sql  []string
	args [][]any
	rows []pgx.Row
	open []openRevision
}

func (p *statementPool) record(sql string, args []any) {
	p.sql = append(p.sql, sql)
	p.args = append(p.args, args)
}

func (p *statementPool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	p.record(sql, args)
	return &openRevisionRows{revs: p.open}, nil
}

func (p *statementPool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.record(sql, args)
	if len(p.rows) == 0 {
		return errRow{err: pgx.ErrNoRows}
	}
	row := p.rows[0]
	p.rows = p.rows[1:]
	return row
}

func (p *statementPool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.record(sql, args)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (p *statementPool) Begin(context.Context) (pgx.Tx, error) { return nil, nil }

func (p *statementPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

func (p *statementPool) index(fragment string) int {
	for i, sql := range p.sql {
		if strings.Contains(sql, fragment) {
			return i
		}
	}
	return -1
}

type scanFunc func(dest ...any) error

func (f scanFunc) Scan(dest ...any) error { return f(dest...) }

// revisionRow serves rev to Store.Get, content included.
func revisionRow(rev *Revision) pgx.Row {
	return scanFunc(func(dest ...any) error {
		if err := (fakeRow{rev: rev}).Scan(dest...); err != nil {
			return err
		}
		*dest[7].(*json.RawMessage) = rev.Content
		return nil
	})
}

func valueRow[T any](v T) pgx.Row {
	return scanFunc(func(dest ...any) error {
		*dest[0].(*T) = v
		return nil
	})
}

func operatorCtx(tenantID, companyID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		UserID: "operator-1", TenantID: tenantID, CompanyID: companyID, Role: "platform_admin",
	})
}

func companyLogicRevision(tenantID, companyID string) *Revision {
	rev := baseRevision()
	rev.TenantID, rev.CompanyID, rev.ScopeLevel = tenantID, companyID, ScopeCompany
	rev.ResourceType, rev.ResourceID = ResourceLogic, "pricing.resolve"
	rev.Status, rev.RevisionNumber = StatusSuperseded, 1
	rev.Content = json.RawMessage(`{"graph":{"nodes":[]}}`)
	return rev
}

// A platform operator reads revisions of every tenant, and a restore is
// submitted to the operator's own scope; a source from another tenant or
// company was copied there.
func TestRequestLiveRestore_RefusesASourceOutsideTheTargetScope(t *testing.T) {
	operator := operatorCtx("tenant-1", "company-a")
	for name, source := range map[string]*Revision{
		"another tenant":  companyLogicRevision("tenant-2", "company-x"),
		"another company": companyLogicRevision("tenant-1", "company-b"),
	} {
		t.Run(name, func(t *testing.T) {
			pool := &statementPool{rows: []pgx.Row{revisionRow(source), valueRow(false), valueRow(2)}}
			store := NewStore(pool, testutil.NoOpTxManager{})

			restored, err := store.RequestLiveRestore(operator, source.ID, "")
			if !apperr.IsNotFound(err) {
				t.Fatalf("want NotFound, got restored=%+v err=%v", restored, err)
			}
			if i := pool.index("INSERT INTO code_revisions"); i >= 0 {
				t.Fatalf("a refused restore inserted a revision: %v", pool.sql)
			}
		})
	}

	source := companyLogicRevision("tenant-1", "company-a")
	pool := &statementPool{rows: []pgx.Row{revisionRow(source), valueRow(false), valueRow(2)}}
	restored, err := NewStore(pool, testutil.NoOpTxManager{}).RequestLiveRestore(operator, source.ID, "")
	if err != nil {
		t.Fatalf("restore within the source's scope: %v", err)
	}
	if restored.TenantID != "tenant-1" || restored.CompanyID != "company-a" || restored.ParentRevisionID != source.ID {
		t.Fatalf("restored revision = %+v", restored)
	}
	if want := fmt.Sprintf("Back to version %d", source.RevisionNumber); restored.ChangeSummary != want {
		t.Errorf("the history says %q, want %q", restored.ChangeSummary, want)
	}
}

// Superseding the live revision does not see one another transaction is
// publishing, so every write that changes what is live locks the slot of the
// REVISION's scope, and rewrites its first revision so a stale REPEATABLE READ
// snapshot fails, before it reads or writes the slot.
func TestLiveSlotWritesLockTheSlotFirst(t *testing.T) {
	pending := companyLogicRevision("tenant-1", "company-a")
	pending.Status = StatusPendingApproval
	submitter := tenant.WithScope(context.Background(), tenant.Scope{
		UserID: pending.SubmittedByID, TenantID: "tenant-1", CompanyID: "company-a", Role: "tenant_admin",
	})
	cases := []struct {
		name  string
		pool  *statementPool
		run   func(*Store) error
		after []string
	}{
		{
			name: "approve by an operator of another company",
			pool: &statementPool{rows: []pgx.Row{revisionRow(pending)}},
			run: func(s *Store) error {
				_, err := s.Approve(operatorCtx("tenant-1", "company-b"), pending.ID)
				return err
			},
			after: []string{"SET status = 'superseded'", "SET status = 'published'"},
		},
		{
			name: "publish own",
			pool: &statementPool{rows: []pgx.Row{revisionRow(pending)}},
			run: func(s *Store) error {
				_, err := s.PublishOwn(submitter, pending.ID)
				return err
			},
			after: []string{"SET status = 'superseded'", "SET status = 'published'"},
		},
		{
			name: "record applied",
			pool: &statementPool{rows: []pgx.Row{errRow{err: pgx.ErrNoRows}, valueRow(3)}},
			run: func(s *Store) error {
				_, _, err := s.RecordApplied(companyCtx("company-a"), ResourceLogic, "pricing.resolve", map[string]any{"v": 3}, "save")
				return err
			},
			after: []string{"SELECT id, revision_number, content_hash", "SET status = 'superseded'", "INSERT INTO code_revisions"},
		},
		{
			name: "retire",
			pool: &statementPool{open: []openRevision{{id: "rev-live", status: StatusPublished}}},
			run: func(s *Store) error {
				_, err := s.WithAuthz(granting("workflowlogic.publish")).
					Retire(companyCtx("company-a"), ResourceLogic, "pricing.resolve", RetireOptions{})
				return err
			},
			after: []string{"FOR UPDATE", "SET status = 'superseded'"},
		},
	}
	wantKey := []any{"tenant-1", "company-a", ResourceLogic, "pricing.resolve"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(registerTestPublishTargets(NewStore(tc.pool, testutil.NoOpTxManager{}))); err != nil {
				t.Fatal(err)
			}
			lock := tc.pool.index("pg_advisory_xact_lock")
			touch := tc.pool.index("SET status = status")
			if lock < 0 || touch <= lock {
				t.Fatalf("want the slot lock, then the first revision rewritten: %v", tc.pool.sql)
			}
			for _, fragment := range tc.after {
				if i := tc.pool.index(fragment); i <= touch {
					t.Fatalf("%q ran at %d, before the slot was locked at %d: %v", fragment, i, touch, tc.pool.sql)
				}
			}
			for _, stmt := range []int{lock, touch} {
				for i, arg := range wantKey {
					if tc.pool.args[stmt][i] != arg {
						t.Fatalf("%q arg %d = %v, want %v", tc.pool.sql[stmt], i, tc.pool.args[stmt][i], arg)
					}
				}
			}
		})
	}
}
