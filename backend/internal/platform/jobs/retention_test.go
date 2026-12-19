package jobs

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
)

type softDeleteTableRows struct {
	tables [][2]string
	index  int
}

func (r *softDeleteTableRows) Close()                                       {}
func (r *softDeleteTableRows) Err() error                                   { return nil }
func (r *softDeleteTableRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("SELECT") }
func (r *softDeleteTableRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *softDeleteTableRows) Values() ([]any, error)                       { return nil, nil }
func (r *softDeleteTableRows) RawValues() [][]byte                          { return nil }
func (r *softDeleteTableRows) Conn() *pgx.Conn                              { return nil }
func (r *softDeleteTableRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }

func (r *softDeleteTableRows) Next() bool {
	r.index++
	return r.index < len(r.tables)
}

func (r *softDeleteTableRows) Scan(dest ...any) error {
	*(dest[0].(*string)) = r.tables[r.index][0]
	*(dest[1].(*string)) = r.tables[r.index][1]
	return nil
}

type softDeletePurgePool struct {
	dbpkg.Pool
	rows       pgx.Rows
	execErrors map[string]error
	executed   []string
}

func (p *softDeletePurgePool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "ctid") {
		// The row-by-row fallback of a table blocked by a foreign key: no rows here.
		return &softDeleteTableRows{index: -1}, nil
	}
	return p.rows, nil
}

func (p *softDeletePurgePool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	for table, err := range p.execErrors {
		if strings.Contains(sql, `"`+table+`"`) {
			p.executed = append(p.executed, table)
			return pgconn.CommandTag{}, err
		}
	}
	for _, table := range []string{"first_failure", "successful_table", "later_failure"} {
		if strings.Contains(sql, `"`+table+`"`) {
			p.executed = append(p.executed, table)
			break
		}
	}
	return pgconn.NewCommandTag("DELETE 1"), nil
}

// purgeAnyTable lets the purge touch the fixtures' made-up tables, which no
// ERP suite owns.
func purgeAnyTable(t *testing.T) {
	t.Helper()
	prev := softDeletePurgeable
	softDeletePurgeable = func(string) (bool, error) { return true, nil }
	t.Cleanup(func() { softDeletePurgeable = prev })
}

func TestPurgeOldSoftDeletes_AggregatesFailuresAndContinues(t *testing.T) {
	purgeAnyTable(t)
	firstErr := errors.New("first purge failed")
	laterErr := errors.New("later purge failed")
	pool := &softDeletePurgePool{
		rows: &softDeleteTableRows{
			tables: [][2]string{
				{"public", "first_failure"},
				{"public", "successful_table"},
				{"public", "later_failure"},
			},
			index: -1,
		},
		execErrors: map[string]error{
			"first_failure": firstErr,
			"later_failure": laterErr,
		},
	}

	err := purgeOldSoftDeletes(context.Background(), pool, 90, slog.Default())
	if !errors.Is(err, firstErr) || !errors.Is(err, laterErr) {
		t.Fatalf("expected aggregate error to contain both failures, got %v", err)
	}
	if got, want := strings.Join(pool.executed, ","), "first_failure,successful_table,later_failure"; got != want {
		t.Fatalf("executed tables = %q, want %q", got, want)
	}
	if !strings.Contains(err.Error(), "public.first_failure") || !strings.Contains(err.Error(), "public.later_failure") {
		t.Fatalf("aggregate error must identify failed tables, got %v", err)
	}
}

func TestPurgeOldSoftDeletes_DefersRowsStillReferencedByForeignKeys(t *testing.T) {
	purgeAnyTable(t)
	pool := &softDeletePurgePool{
		rows: &softDeleteTableRows{
			tables: [][2]string{
				{"public", "blocked_parent"},
				{"public", "successful_table"},
			},
			index: -1,
		},
		execErrors: map[string]error{
			"blocked_parent": &pgconn.PgError{
				Code:           "23503",
				ConstraintName: "child_parent_id_fkey",
			},
		},
	}

	if err := purgeOldSoftDeletes(context.Background(), pool, 90, slog.Default()); err != nil {
		t.Fatalf("foreign-key-blocked rows should be deferred, got %v", err)
	}
	if got, want := strings.Join(pool.executed, ","), "blocked_parent,successful_table"; got != want {
		t.Fatalf("executed tables = %q, want %q", got, want)
	}
}

// The ERP shares Pad's database: a table no ERP suite owns is Pad's, and its
// soft-deleted rows are never purged.
func TestPurgeOldSoftDeletes_SkipsTablesTheERPDoesNotOwn(t *testing.T) {
	prev := softDeletePurgeable
	softDeletePurgeable = func(table string) (bool, error) { return table == "successful_table", nil }
	t.Cleanup(func() { softDeletePurgeable = prev })
	pool := &softDeletePurgePool{
		rows: &softDeleteTableRows{
			tables: [][2]string{{"public", "first_failure"}, {"commerce", "successful_table"}, {"public", "later_failure"}},
			index:  -1,
		},
	}
	if err := purgeOldSoftDeletes(context.Background(), pool, 90, slog.Default()); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if got := strings.Join(pool.executed, ","); got != "successful_table" {
		t.Fatalf("purged %q, want only the ERP table", got)
	}
}

func TestOwnedByERPKnowsERPTablesOnly(t *testing.T) {
	for table, want := range map[string]bool{
		"approval_token_nonces": true, // an ERP ledger (suites.tableOwners)
		"journal_post_requests": true,
		"profiles":              false, // Pad's
		"zz_not_a_table":        false,
	} {
		got, err := ownedByERP(table)
		if err != nil || got != want {
			t.Fatalf("ownedByERP(%q) = %v, %v; want %v", table, got, err, want)
		}
	}
}
