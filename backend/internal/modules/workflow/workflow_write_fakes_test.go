package workflow

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// passthroughTx is a transaction over a fake pool: statements run on the
// pool, commit and rollback do nothing. Methods the workflow writes do not
// use are left to the nil embedded interface.
type passthroughTx struct {
	pgx.Tx
	db db.DBTX
}

func (t passthroughTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return t.db.Exec(ctx, sql, args...)
}

func (t passthroughTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return t.db.Query(ctx, sql, args...)
}

func (t passthroughTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return t.db.QueryRow(ctx, sql, args...)
}

func (passthroughTx) Commit(context.Context) error   { return nil }
func (passthroughTx) Rollback(context.Context) error { return nil }

// txPool gives a fake pool working transactions: a workflow write and its
// trigger rows go through one.
type txPool struct{ db.Pool }

func (p txPool) Begin(context.Context) (pgx.Tx, error) { return passthroughTx{db: p.Pool}, nil }

func (p txPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) { return p.Begin(ctx) }

// storedWorkflowVersion is the updated_at of the workflow versionedWorkflowPool holds.
var storedWorkflowVersion = time.Date(2026, 10, 5, 8, 0, 0, 123456000, time.UTC)

// versionedWorkflowPool holds one workflow with a fixed version and records
// the statements written to it.
type versionedWorkflowPool struct {
	emptyPool
	execs []string
}

func (p *versionedWorkflowPool) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "UPDATE workflows SET enabled"):
		p.execs = append(p.execs, sql)
		return mockRow{scanFunc: func(dest ...any) error {
			*(dest[0].(*time.Time)) = storedWorkflowVersion.Add(time.Second)
			return nil
		}}
	case strings.Contains(sql, "FROM workflows"):
		return mockRow{scanFunc: func(dest ...any) error {
			if err := seedWorkflowScan(dest...); err != nil {
				return err
			}
			*(dest[8].(*time.Time)) = storedWorkflowVersion
			return nil
		}}
	}
	return mockRow{scanFunc: func(...any) error { return pgx.ErrNoRows }}
}

func (p *versionedWorkflowPool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	p.execs = append(p.execs, sql)
	return pgconn.NewCommandTag("DELETE 0"), nil
}

func (p *versionedWorkflowPool) wrote(fragment string) bool {
	for _, sql := range p.execs {
		if strings.Contains(sql, fragment) {
			return true
		}
	}
	return false
}

type mockRow struct {
	scanFunc func(dest ...any) error
}

func (r mockRow) Scan(dest ...any) error {
	return r.scanFunc(dest...)
}

// updatableWorkflowPool holds one stored workflow and accepts its update.
type updatableWorkflowPool struct{ versionedWorkflowPool }

func (p *updatableWorkflowPool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	p.execs = append(p.execs, sql)
	if strings.Contains(sql, "UPDATE workflows") {
		return pgconn.NewCommandTag("UPDATE 1"), nil
	}
	return pgconn.NewCommandTag("DELETE 0"), nil
}
