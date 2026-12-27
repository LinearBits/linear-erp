package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

type dashMockRows struct {
	rows    [][]any
	index   int
	errVal  error
	scanErr error
}

func (m *dashMockRows) Close()                                       {}
func (m *dashMockRows) Err() error                                   { return m.errVal }
func (m *dashMockRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("") }
func (m *dashMockRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (m *dashMockRows) Next() bool {
	if m.index < len(m.rows) {
		m.index++
		return true
	}
	return false
}
func (m *dashMockRows) Scan(dest ...any) error {
	if m.scanErr != nil {
		return m.scanErr
	}
	if m.index <= 0 || m.index > len(m.rows) {
		return errors.New("no row")
	}
	row := m.rows[m.index-1]
	for i, val := range row {
		if i >= len(dest) {
			break
		}
		switch d := dest[i].(type) {
		case *string:
			*d = val.(string)
		case *bool:
			*d = val.(bool)
		case *int64:
			*d = val.(int64)
		case *float64:
			*d = val.(float64)
		case *[]byte:
			switch v := val.(type) {
			case []byte:
				*d = v
			case string:
				*d = []byte(v)
			default:
				b, _ := json.Marshal(v)
				*d = b
			}
		case *int:
			*d = val.(int)
		}
	}
	return nil
}
func (m *dashMockRows) Values() ([]any, error) { return nil, errors.New("not implemented") }
func (m *dashMockRows) RawValues() [][]byte    { return nil }
func (m *dashMockRows) Conn() *pgx.Conn        { return nil }
func (m *dashMockRows) TypeMap() *pgtype.Map   { return pgtype.NewMap() }

type dashMockRow struct {
	scan func(dest ...any) error
}

func (r dashMockRow) Scan(dest ...any) error {
	if r.scan != nil {
		return r.scan(dest...)
	}
	return nil
}

type dashMockPool struct {
	queryFunc    func(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	queryRowFunc func(ctx context.Context, sql string, args ...any) pgx.Row
	execFunc     func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	beginErr     error
}

func (p *dashMockPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if p.queryFunc != nil {
		return p.queryFunc(ctx, sql, args...)
	}
	return nil, errors.New("query not implemented")
}
func (p *dashMockPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if p.queryRowFunc != nil {
		return p.queryRowFunc(ctx, sql, args...)
	}
	return dashMockRow{scan: func(dest ...any) error { return errors.New("count failed") }}
}
func (p *dashMockPool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if p.execFunc != nil {
		return p.execFunc(ctx, sql, args...)
	}
	return pgconn.NewCommandTag("INSERT 1"), nil
}
func (p *dashMockPool) Begin(_ context.Context) (pgx.Tx, error) {
	if p.beginErr != nil {
		return nil, p.beginErr
	}
	return &dashMockTx{pool: p}, nil
}
func (p *dashMockPool) BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

type dashMockTx struct {
	pool *dashMockPool
}

func (t *dashMockTx) Begin(context.Context) (pgx.Tx, error) { return t, nil }
func (t *dashMockTx) Commit(context.Context) error          { return nil }
func (t *dashMockTx) Rollback(context.Context) error        { return nil }
func (t *dashMockTx) CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error) {
	return 0, errors.New("not implemented")
}
func (t *dashMockTx) SendBatch(context.Context, *pgx.Batch) pgx.BatchResults { return nil }
func (t *dashMockTx) LargeObjects() pgx.LargeObjects                         { return pgx.LargeObjects{} }
func (t *dashMockTx) Prepare(context.Context, string, string) (*pgconn.StatementDescription, error) {
	return nil, errors.New("not implemented")
}
func (t *dashMockTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return t.pool.Query(ctx, sql, args...)
}
func (t *dashMockTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return t.pool.QueryRow(ctx, sql, args...)
}
func (t *dashMockTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return t.pool.Exec(ctx, sql, args...)
}
func (t *dashMockTx) Conn() *pgx.Conn { return nil }

var _ db.Pool = (*dashMockPool)(nil)

func TestListDashboardTemplates_QueryError(t *testing.T) {
	repo := New(&dashMockPool{
		queryFunc: func(context.Context, string, ...any) (pgx.Rows, error) {
			return nil, errors.New("query failed")
		},
	})
	_, err := repo.ListDashboardTemplates(context.Background(), "t1", "c1", "")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestListDashboardTemplates_Success(t *testing.T) {
	repo := New(&dashMockPool{
		queryFunc: func(context.Context, string, ...any) (pgx.Rows, error) {
			return &dashMockRows{
				rows: [][]any{{"id1", "c1", "admin_default", "Admin", "tenant", "role-1", true, []byte(`{"order":["kpi_revenue"]}`)}},
			}, nil
		},
	})
	out, err := repo.ListDashboardTemplates(context.Background(), "t1", "c1", "admin_default")
	if err != nil || len(out) != 1 || out[0].DashboardKey != "admin_default" || out[0].Layout == nil {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestSaveDashboardTemplate_ExecError(t *testing.T) {
	repo := New(&dashMockPool{
		execFunc: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag(""), errors.New("exec failed")
		},
	})
	err := repo.SaveDashboardTemplate(context.Background(), "id1", "t1", "c1", "key", "Label", "tenant", "", "", false, nil, time.Now())
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestSaveDashboardTemplate_Success(t *testing.T) {
	repo := New(&dashMockPool{})
	err := repo.SaveDashboardTemplate(context.Background(), "id1", "t1", "", "key", "Label", "tenant", "", "u1", true, []byte(`{"order":["a"]}`), time.Now())
	if err != nil {
		t.Fatal(err)
	}
}

func TestDeleteWidgetInstance(t *testing.T) {
	var gotSQL string
	var gotArgs []any
	repo := New(&dashMockPool{
		execFunc: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			gotSQL = sql
			gotArgs = args
			return pgconn.NewCommandTag("DELETE 1"), nil
		},
	})
	if err := repo.DeleteWidgetInstance(context.Background(), "w1", "t1", "c1"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotSQL, "company_id") {
		t.Fatalf("expected company_id predicate in delete SQL, got: %s", gotSQL)
	}
	if len(gotArgs) != 3 || gotArgs[2] != "c1" {
		t.Fatalf("expected companyID bound as third arg, got args=%v", gotArgs)
	}
}

// Repair 55: a miss (zero rows affected — wrong company, or a genuinely
// unknown id) must report an error rather than success.
func TestDeleteWidgetInstance_ZeroRowsIsNotFound(t *testing.T) {
	repo := New(&dashMockPool{
		execFunc: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
	})
	err := repo.DeleteWidgetInstance(context.Background(), "w1", "t1", "c1")
	if err == nil {
		t.Fatal("expected not-found error on zero rows affected")
	}
}

func TestDeleteWidgetInstance_NoCompanyScopeMatchesTenantWideOnly(t *testing.T) {
	var gotSQL string
	var gotArgs []any
	repo := New(&dashMockPool{
		execFunc: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			gotSQL = sql
			gotArgs = args
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	})
	if err := repo.DeleteWidgetInstance(context.Background(), "w1", "t1", ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotSQL, "company_id IS NOT DISTINCT FROM NULLIF($3,'')") || len(gotArgs) != 3 || gotArgs[2] != "" {
		t.Fatalf("expected exact tenant-wide scope, sql=%s args=%v", gotSQL, gotArgs)
	}
}

func TestListWidgetInstances_Success(t *testing.T) {
	configJSON, _ := json.Marshal(map[string]any{"entity": "Sale"})
	repo := New(&dashMockPool{
		queryFunc: func(context.Context, string, ...any) (pgx.Rows, error) {
			return &dashMockRows{
				rows: [][]any{{
					"w1", "c1", "def1", "admin_default", "kpi-metric", "Revenue",
					configJSON, 0, "md", "", true, "tenant", []byte(`{"route":"/sales"}`),
				}},
			}, nil
		},
	})
	out, err := repo.ListWidgetInstances(context.Background(), "t1", "c1", "admin_default")
	if err != nil || len(out) != 1 || out[0].Title != "Revenue" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestResolveDashboardForUser_Success(t *testing.T) {
	var gotSQL string
	repo := New(&dashMockPool{
		queryFunc: func(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
			gotSQL = sql
			return &dashMockRows{
				rows: [][]any{{
					"w2", "c1", "def2", "sales", "chart-timeseries", "Sales",
					[]byte(`{}`), 1, "lg", "400", true, "tenant", []byte(nil),
				}},
			}, nil
		},
	})
	out, err := repo.ResolveDashboardForUser(context.Background(), "t1", "c1", "sales", []string{"role-admin"})
	if err != nil || len(out) != 1 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if !strings.Contains(gotSQL, "is_visible_default = TRUE") {
		t.Fatalf("expected ResolveDashboardForUser SQL to filter is_visible_default = TRUE, got: %s", gotSQL)
	}
}

func TestAssignDashboardToRole(t *testing.T) {
	repo := New(&dashMockPool{})
	if err := repo.AssignDashboardToRole(context.Background(), "id1", "t1", "c1", "admin_default", "Admin", "role-admin", "u1", true, nil, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestNullIfEmpty(t *testing.T) {
	if nullIfEmpty("") != nil {
		t.Fatal("expected nil")
	}
	if nullIfEmpty("x") != "x" {
		t.Fatal("expected value")
	}
}

func TestScanWidgetInstanceRows_InvalidConfigFails(t *testing.T) {
	rows := &dashMockRows{
		rows: [][]any{{
			"w3", "c1", "def3", "admin_default", "kpi-metric", "Bad JSON",
			[]byte("{"), 0, "md", "", true, "tenant", []byte(nil),
		}},
	}
	out, err := scanWidgetInstanceRows(rows)
	if err == nil || len(out) != 0 {
		t.Fatalf("expected decode error, out=%+v err=%v", out, err)
	}
}

func TestSaveWidgetInstance(t *testing.T) {
	var gotSQL string
	repo := New(&dashMockPool{
		execFunc: func(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
			gotSQL = sql
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	})
	err := repo.SaveWidgetInstance(
		context.Background(), "w1", "t1", "c1", "def1", "admin_default", "kpi-metric", "Revenue",
		[]byte(`{"entity":"Sale"}`), "md", "200", true, []byte(`{}`), "u1", time.Now(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotSQL, "IS NOT DISTINCT FROM EXCLUDED.company_id") {
		t.Fatalf("expected company_id conflict guard in save SQL, got: %s", gotSQL)
	}
}

// When the id already exists under a different tenant/company, the ON
// CONFLICT DO UPDATE ... WHERE guard does not match, so nothing is written;
// zero rows affected surfaces as an error.
func TestSaveWidgetInstance_ConflictWithAnotherCompanyIsError(t *testing.T) {
	repo := New(&dashMockPool{
		execFunc: func(context.Context, string, ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		},
	})
	err := repo.SaveWidgetInstance(
		context.Background(), "w1", "t1", "c2", "def1", "admin_default", "kpi-metric", "Revenue",
		[]byte(`{"entity":"Sale"}`), "md", "200", true, []byte(`{}`), "u1", time.Now(),
	)
	if err == nil {
		t.Fatal("expected conflict error when the id belongs to another company")
	}
}

func TestRepository_QueryErrors(t *testing.T) {
	pool := &dashMockPool{
		queryFunc: func(context.Context, string, ...any) (pgx.Rows, error) {
			return nil, errors.New("fail")
		},
	}
	repo := New(pool)
	if _, err := repo.ListWidgetInstances(context.Background(), "t1", "c1", ""); err == nil {
		t.Fatal("expected list widgets error")
	}
	if _, err := repo.ResolveDashboardForUser(context.Background(), "t1", "c1", "k", []string{"r"}); err == nil {
		t.Fatal("expected resolve error")
	}
}
