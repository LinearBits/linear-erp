package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestBaseRepositoryCRUDPaths(t *testing.T) {
	const (
		id1 = "11111111-1111-1111-1111-111111111111"
		id2 = "22222222-2222-2222-2222-222222222222"
		id3 = "33333333-3333-3333-3333-333333333333"
	)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "ten-1", CompanyID: "cmp-1"})
	pool := &baseCRUDPool{
		row: baseCRUDRow{values: []any{id1}},
		tag: pgconn.NewCommandTag("UPDATE 1"),
	}
	repo := NewBaseRepository[map[string]any](pool, "products")

	model := map[string]any{"id": id1, "name": "Widget"}
	if err := repo.Create(ctx, &model); err != nil {
		t.Fatalf("create: %v", err)
	}
	if !strings.Contains(pool.lastQueryRowSQL, `INSERT INTO "products"`) {
		t.Fatalf("unexpected create SQL: %s", pool.lastQueryRowSQL)
	}
	payload := pool.lastQueryRowArgs[0].(string)
	if !strings.Contains(payload, `"tenant_id":"ten-1"`) || !strings.Contains(payload, `"company_id":"cmp-1"`) {
		t.Fatalf("expected scoped payload, got %s", payload)
	}

	pool.row = baseCRUDRow{values: []any{[]byte(`{"id":"11111111-1111-1111-1111-111111111111","name":"Widget","tenant_id":"ten-1","company_id":"cmp-1"}`)}}
	got, err := repo.GetByID(ctx, "", "", id1)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if (*got)["name"] != "Widget" || !strings.Contains(pool.lastQueryRowSQL, "SELECT row_to_json") {
		t.Fatalf("unexpected get result: %+v sql=%s", got, pool.lastQueryRowSQL)
	}

	(*got)["name"] = "Updated"
	if err := repo.Update(ctx, got); err != nil {
		t.Fatalf("update: %v", err)
	}
	if !strings.Contains(pool.lastExecSQL, `UPDATE "products" SET raw_payload`) {
		t.Fatalf("unexpected update SQL: %s", pool.lastExecSQL)
	}

	if err := repo.Delete(ctx, "", "", id1); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if !strings.Contains(pool.lastExecSQL, "deleted_at = NOW()") {
		t.Fatalf("unexpected delete SQL: %s", pool.lastExecSQL)
	}

	if err := repo.BulkCreate(ctx, []map[string]any{{"id": id2}, {"id": id3}}); err != nil {
		t.Fatalf("bulk create: %v", err)
	}
	if !strings.Contains(pool.lastExecSQL, "VALUES") || len(pool.lastExecArgs) != 6 {
		t.Fatalf("unexpected bulk create sql=%s args=%v", pool.lastExecSQL, pool.lastExecArgs)
	}
	if err := repo.BulkCreate(ctx, nil); err != nil {
		t.Fatalf("empty bulk create: %v", err)
	}
}

func TestBaseRepositoryCRUDErrors(t *testing.T) {
	const id1 = "11111111-1111-1111-1111-111111111111"
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "ten-1", CompanyID: "cmp-1"})
	pool := &baseCRUDPool{tag: pgconn.NewCommandTag("UPDATE 0")}
	repo := NewBaseRepository[map[string]any](pool, "products")

	if err := repo.Update(ctx, &map[string]any{"id": id1}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected update no rows, got %v", err)
	}
	if err := repo.Delete(ctx, "", "", id1); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected delete no rows, got %v", err)
	}

	pool.err = errors.New("db down")
	if err := repo.Create(ctx, &map[string]any{"id": id1}); err == nil {
		t.Fatal("expected create db error")
	}
	if _, err := repo.GetByID(ctx, "", "", id1); err == nil {
		t.Fatal("expected get db error")
	}
	if err := repo.Update(ctx, &map[string]any{"id": id1}); err == nil {
		t.Fatal("expected update db error")
	}
	if err := repo.Delete(ctx, "", "", id1); err == nil {
		t.Fatal("expected delete db error")
	}
}

func TestBaseRepositoryGetByIDRejectsBadJSON(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "ten-1", CompanyID: "cmp-1"})
	pool := &baseCRUDPool{row: baseCRUDRow{values: []any{[]byte(`{`)}}}
	repo := NewBaseRepository[map[string]any](pool, "products")
	if _, err := repo.GetByID(ctx, "", "", "11111111-1111-1111-1111-111111111111"); err == nil {
		t.Fatal("expected JSON unmarshal error")
	}
}

func TestBaseRepositoryRejectsMalformedID(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "ten-1", CompanyID: "cmp-1"})
	pool := &baseCRUDPool{}
	repo := NewBaseRepository[map[string]any](pool, "products")

	if _, err := repo.GetByID(ctx, "", "", " "); err == nil || !strings.Contains(err.Error(), "id is required") {
		t.Fatalf("expected required id error, got %v", err)
	}
	if err := repo.Delete(ctx, "", "", "not an id"); err == nil || !strings.Contains(err.Error(), "valid entity ID") {
		t.Fatalf("expected invalid id error, got %v", err)
	}
}

type baseCRUDPool struct {
	row              baseCRUDRow
	tag              pgconn.CommandTag
	err              error
	lastQueryRowSQL  string
	lastQueryRowArgs []any
	lastExecSQL      string
	lastExecArgs     []any
}

func (p *baseCRUDPool) Begin(context.Context) (pgx.Tx, error) { return nil, nil }

func (p *baseCRUDPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

func (p *baseCRUDPool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, p.err
}

func (p *baseCRUDPool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.lastQueryRowSQL = sql
	p.lastQueryRowArgs = append([]any(nil), args...)
	if p.err != nil {
		return baseCRUDRow{err: p.err}
	}
	return p.row
}

func (p *baseCRUDPool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.lastExecSQL = sql
	p.lastExecArgs = append([]any(nil), args...)
	if p.err != nil {
		return pgconn.CommandTag{}, p.err
	}
	if p.tag.String() == "" {
		return pgconn.NewCommandTag("UPDATE 1"), nil
	}
	return p.tag, nil
}

type baseCRUDRow struct {
	values []any
	err    error
}

func (r baseCRUDRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) > len(r.values) {
		return errors.New("not enough values")
	}
	for i := range dest {
		switch d := dest[i].(type) {
		case *string:
			*d = r.values[i].(string)
		case *[]byte:
			switch v := r.values[i].(type) {
			case []byte:
				*d = v
			case string:
				*d = []byte(v)
			default:
				b, err := json.Marshal(v)
				if err != nil {
					return err
				}
				*d = b
			}
		default:
			return errors.New("unsupported destination")
		}
	}
	return nil
}

var _ db.Pool = (*baseCRUDPool)(nil)
