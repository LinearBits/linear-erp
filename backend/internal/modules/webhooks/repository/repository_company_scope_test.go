package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// hookQueryCapturePool is a minimal db.Pool fake that records the SQL and
// args ListHooksForEvent issues, and returns zero rows.
type hookQueryCapturePool struct {
	sql  string
	args []any
}

func (p *hookQueryCapturePool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	p.sql = sql
	p.args = args
	return &emptyHookRows{}, nil
}

func (p *hookQueryCapturePool) QueryRow(context.Context, string, ...any) pgx.Row {
	return nil
}

func (p *hookQueryCapturePool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.sql = sql
	p.args = args
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (p *hookQueryCapturePool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("unexpected Begin")
}

func (p *hookQueryCapturePool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("unexpected BeginTx")
}

var _ db.Pool = (*hookQueryCapturePool)(nil)

type emptyHookRows struct{}

func (emptyHookRows) Close()                                       {}
func (emptyHookRows) Err() error                                   { return nil }
func (emptyHookRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (emptyHookRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (emptyHookRows) Next() bool                                   { return false }
func (emptyHookRows) Scan(...any) error                            { return nil }
func (emptyHookRows) Values() ([]any, error)                       { return nil, nil }
func (emptyHookRows) RawValues() [][]byte                          { return nil }
func (emptyHookRows) Conn() *pgx.Conn                              { return nil }
func (emptyHookRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }

// Row-level security on webhooks is tenant-only, so the query itself scopes
// an event to its company's hooks.
func TestListHooksForEvent_MatchesTheEventsCompany(t *testing.T) {
	pool := &hookQueryCapturePool{}
	r := &Repository{pool: pool}

	if _, err := r.ListHooksForEvent(context.Background(), "t1", "company-a", "sale.created"); err != nil {
		t.Fatalf("ListHooksForEvent: %v", err)
	}
	if !strings.Contains(pool.sql, "tenant_id = $1 AND company_id = $2") {
		t.Fatalf("expected a company predicate, got query:\n%s", pool.sql)
	}
	if len(pool.args) != 5 || pool.args[0] != "t1" || pool.args[1] != "company-a" || pool.args[2] != `["sale.created"]` {
		t.Fatalf("args=%v, want tenant, company, event, limit, offset", pool.args)
	}
}

func TestEnqueueDeliveries_IncludesCompanyID(t *testing.T) {
	pool := &hookQueryCapturePool{}
	r := &Repository{pool: pool}

	err := r.EnqueueDeliveries(context.Background(), []map[string]any{{
		"id":         "q1",
		"webhook_id": "wh1",
		"tenant_id":  "t1",
		"company_id": "company-a",
		"event":      "sale.created",
		"url":        "https://example.test",
		"secret":     "s",
		"payload":    map[string]any{"k": "v"},
		"status":     "pending",
	}})
	if err != nil && !strings.Contains(err.Error(), "unexpected Exec") {
		t.Fatalf("EnqueueDeliveries: %v", err)
	}
	if !strings.Contains(pool.sql, "company_id") {
		t.Fatalf("expected company_id in enqueue SQL, got:\n%s", pool.sql)
	}
	found := false
	for _, arg := range pool.args {
		if arg == "company-a" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected company-a bound in enqueue args, got %v", pool.args)
	}
}

// Every webhook belongs to a company: an event without one reaches no hook.
func TestListHooksForEvent_NoCompanyMatchesNothing(t *testing.T) {
	pool := &hookQueryCapturePool{}
	r := &Repository{pool: pool}

	hooks, err := r.ListHooksForEvent(context.Background(), "t1", "", "sale.created")
	if err != nil || len(hooks) != 0 {
		t.Fatalf("hooks=%v err=%v, want none", hooks, err)
	}
	if pool.sql != "" {
		t.Fatalf("queried for a company-less event:\n%s", pool.sql)
	}
}
