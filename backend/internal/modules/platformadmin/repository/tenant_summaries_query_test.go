package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	appdb "github.com/LinearBits/linear-erp/internal/platform/db"
)

type summarySpyPool struct {
	sql  string
	args []any
}

func (p *summarySpyPool) Begin(context.Context) (pgx.Tx, error)                  { return nil, nil }
func (p *summarySpyPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) { return nil, nil }
func (p *summarySpyPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (p *summarySpyPool) QueryRow(context.Context, string, ...any) pgx.Row { return nil }
func (p *summarySpyPool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	p.sql = sql
	p.args = args
	return &summaryJSONRows{
		payloads: [][]byte{[]byte(`{"id":"t-1","name":"Acme","company_count":2,"user_count":5,"module_count":3}`)},
	}, nil
}

type summaryJSONRows struct {
	payloads [][]byte
	idx      int
}

func (r *summaryJSONRows) Close()                                       {}
func (r *summaryJSONRows) Err() error                                   { return nil }
func (r *summaryJSONRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *summaryJSONRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *summaryJSONRows) Next() bool {
	if r.idx >= len(r.payloads) {
		return false
	}
	r.idx++
	return true
}
func (r *summaryJSONRows) Scan(dest ...any) error {
	*(dest[0].(*[]byte)) = r.payloads[r.idx-1]
	return nil
}
func (r *summaryJSONRows) Values() ([]any, error) { return nil, nil }
func (r *summaryJSONRows) RawValues() [][]byte    { return nil }
func (r *summaryJSONRows) Conn() *pgx.Conn        { return nil }
func (r *summaryJSONRows) TypeMap() *pgtype.Map   { return pgtype.NewMap() }

var _ appdb.Pool = (*summarySpyPool)(nil)

func TestTenantSummaries_UsesAggregatedCTEsAndLimit(t *testing.T) {
	pool := &summarySpyPool{}
	repo := NewRepository(pool)

	summaries, err := repo.TenantSummaries(context.Background(), map[string]int64{"t-1": 7})
	if err != nil {
		t.Fatalf("TenantSummaries: %v", err)
	}
	if len(summaries) != 1 || summaries[0]["employee_count"] != float64(7) {
		t.Fatalf("unexpected summaries: %+v", summaries)
	}
	if strings.Contains(strings.ToUpper(pool.sql), "LATERAL") {
		t.Fatalf("TenantSummaries must not use correlated LATERAL subqueries: %s", pool.sql)
	}
	for _, want := range []string{"WITH company_stats AS", "user_stats AS", "module_stats AS", "tenant_owners AS", "LIMIT $1"} {
		if !strings.Contains(pool.sql, want) {
			t.Fatalf("TenantSummaries SQL missing %q: %s", want, pool.sql)
		}
	}
	if len(pool.args) != 1 || pool.args[0] != maxTenantSummaryRows {
		t.Fatalf("expected LIMIT arg %d, got %v", maxTenantSummaryRows, pool.args)
	}
}
