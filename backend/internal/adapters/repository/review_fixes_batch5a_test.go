package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type spyBatch5APool struct {
	columns    map[string][]string
	execSQLs   []string
	execArgs   [][]any
	querySQLs  []string
	queryReply func(sql string, args ...any) (pgx.Rows, error)
}

func (p *spyBatch5APool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	p.querySQLs = append(p.querySQLs, sql)
	if strings.Contains(sql, "information_schema.columns") && len(args) == 1 {
		tbl, _ := args[0].(string)
		return &sliceRows{rows: toColRows(p.columns[tbl])}, nil
	}
	if p.queryReply != nil {
		return p.queryReply(sql, args...)
	}
	return &sliceRows{}, nil
}

func (p *spyBatch5APool) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	p.querySQLs = append(p.querySQLs, sql)
	return &countOneRow{}
}

func (p *spyBatch5APool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.execSQLs = append(p.execSQLs, sql)
	p.execArgs = append(p.execArgs, args)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (p *spyBatch5APool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("not implemented")
}

func (p *spyBatch5APool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("not implemented")
}

type countOneRow struct{}

func (countOneRow) Scan(dest ...any) error {
	if len(dest) == 1 {
		switch ptr := dest[0].(type) {
		case *int64:
			*ptr = 1
		case *int32:
			*ptr = 1
		case *int:
			*ptr = 1
		}
	}
	return nil
}

type sliceRows struct {
	pgx.Rows
	rows [][]any
	idx  int
}

func toColRows(cols []string) [][]any {
	out := make([][]any, len(cols))
	for i, c := range cols {
		out[i] = []any{c}
	}
	return out
}

func (r *sliceRows) Close()     {}
func (r *sliceRows) Err() error { return nil }
func (r *sliceRows) Next() bool {
	if r.idx >= len(r.rows) {
		return false
	}
	r.idx++
	return true
}
func (r *sliceRows) Scan(dest ...any) error {
	row := r.rows[r.idx-1]
	for i := range dest {
		if i >= len(row) {
			break
		}
		switch d := dest[i].(type) {
		case *string:
			*d, _ = row[i].(string)
		case *int64:
			*d, _ = row[i].(int64)
		case *[]byte:
			*d, _ = row[i].([]byte)
		}
	}
	return nil
}

func TestGroupedQueryPage_UsesGroupRankOrderNotUnprojectedColumn(t *testing.T) {
	reg := entityregistry.NewRegistry()
	orig := entityregistry.DefaultRegistry()
	entityregistry.SetDefaultRegistryForTest(reg)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(orig) })
	reg.Register(entityregistry.EntityDefinition{Name: "Product", TableName: "products"})

	entitypolicy.Register("Product", entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
		SoftDeletable: true,
	})

	pool := &spyBatch5APool{
		columns: map[string][]string{
			"products": {"id", "tenant_id", "company_id", "status", "name", "sku", "deleted_at"},
		},
		queryReply: func(sql string, _ ...any) (pgx.Rows, error) {
			if strings.Contains(sql, "GROUP BY") {
				return &sliceRows{rows: [][]any{{"active", int64(1)}}}, nil
			}
			return &sliceRows{}, nil
		},
	}
	repo := NewPostgresEntityRepository(pool)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	_, err := repo.QueryEntityPage(ctx, "Product", plugincaps.QueryPageParams{
		Filters:           map[string]any{"__fields": []string{"id", "status"}},
		Sort:              "sku",
		GroupBy:           "status",
		GroupBuckets:      true,
		IncludeGroupItems: true,
		Limit:             10,
	})
	if err != nil {
		t.Fatalf("QueryEntityPage failed: %v", err)
	}
	var dataSQL string
	for _, s := range pool.querySQLs {
		if strings.Contains(s, "row_to_json(s)") {
			dataSQL = s
			break
		}
	}
	if dataSQL == "" {
		t.Fatalf("expected grouped items SQL query, got %v", pool.querySQLs)
	}
	if !strings.Contains(dataSQL, "ORDER BY s._group_key ASC, s._group_rank ASC") {
		t.Fatalf("expected outer ORDER BY s._group_rank ASC, got: %s", dataSQL)
	}
	if strings.Contains(dataSQL, "s.sku") {
		t.Fatalf("outer ORDER BY must not reference unprojected s.sku: %s", dataSQL)
	}
}

func TestBulkUpdateStatus_EnforcesWriteScopeTenantCompanyAndSoftDelete(t *testing.T) {
	reg := entityregistry.NewRegistry()
	orig := entityregistry.DefaultRegistry()
	entityregistry.SetDefaultRegistryForTest(reg)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(orig) })
	reg.Register(entityregistry.EntityDefinition{Name: "Invoice", TableName: "invoices"})
	reg.Register(entityregistry.EntityDefinition{Name: "EphemeralJob", TableName: "ephemeral_jobs"})

	entitypolicy.Register("Invoice", entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
		SoftDeletable: true,
	})
	entitypolicy.Register("EphemeralJob", entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
		SoftDeletable: false,
	})

	pool := &spyBatch5APool{}
	repo := NewPostgresEntityRepository(pool)

	_, err := repo.BulkUpdateStatus(context.Background(), "Invoice", "posted", []string{"inv-1"}, time.Now())
	if !apperr.IsClientStatus(err) {
		t.Fatalf("expected client scope error when tenant/company missing, got %v", err)
	}
	if len(pool.execSQLs) != 0 {
		t.Fatalf("expected zero SQL executions on missing scope, got %v", pool.execSQLs)
	}

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1", UserID: "u-1"})
	if _, err := repo.BulkUpdateStatus(ctx, "Invoice", "posted", []string{"inv-1"}, time.Now()); err != nil {
		t.Fatalf("BulkUpdateStatus(Invoice) failed: %v", err)
	}
	gotSoft := pool.execSQLs[0]
	for _, want := range []string{"tenant_id = $4", "company_id = $5", "deleted_at IS NULL"} {
		if !strings.Contains(gotSoft, want) {
			t.Fatalf("Invoice BulkUpdateStatus SQL missing %q: %s", want, gotSoft)
		}
	}

	if _, err := repo.BulkUpdateStatus(ctx, "EphemeralJob", "done", []string{"job-1"}, time.Now()); err != nil {
		t.Fatalf("BulkUpdateStatus(EphemeralJob) failed: %v", err)
	}
	gotHard := pool.execSQLs[1]
	if strings.Contains(gotHard, "deleted_at IS NULL") {
		t.Fatalf("non-soft-deletable BulkUpdateStatus SQL must not include deleted_at IS NULL: %s", gotHard)
	}
}

func TestBuildNumericFilter_IneAnySlice(t *testing.T) {
	frags, args, err := buildNumericFilter("status", map[string]any{"$ine": []any{"voided", "cancelled"}}, 3, nil)
	want := "(status IS NULL OR upper(btrim(status::text)) <> ALL (SELECT upper(btrim(t)) FROM unnest($3::text[]) t))"
	if err != nil || len(frags) != 1 || frags[0] != want || len(args) != 1 {
		t.Fatalf("frags = %v, args = %v, err = %v", frags, args, err)
	}
	texts, ok := args[0].([]string)
	if !ok || len(texts) != 2 || texts[0] != "voided" || texts[1] != "cancelled" {
		t.Fatalf("expected []string arg for $ine unnest, got %#v", args[0])
	}
}

func TestListWithCursor_DoesNotMutateCallerFilters(t *testing.T) {
	reg := entityregistry.NewRegistry()
	orig := entityregistry.DefaultRegistry()
	entityregistry.SetDefaultRegistryForTest(reg)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(orig) })
	reg.Register(entityregistry.EntityDefinition{Name: "Product", TableName: "products"})
	entitypolicy.Register("Product", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})

	pool := &spyBatch5APool{
		columns: map[string][]string{
			"products": {"id", "tenant_id", "company_id", "name", "status"},
		},
	}
	repo := NewPostgresEntityRepository(pool)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	filters := map[string]any{
		"status":          "active",
		"__fields":        []string{"id", "name"},
		"nonexistent_col": "x",
	}
	_, _, _, err := repo.ListWithCursor(ctx, "Product", filters, 10, "")
	if err != nil {
		t.Fatalf("ListWithCursor failed: %v", err)
	}
	if _, ok := filters["__fields"]; !ok {
		t.Fatalf("expected __fields to remain in caller filters, got %#v", filters)
	}
	if _, ok := filters["nonexistent_col"]; !ok {
		t.Fatalf("expected caller filters map not to be mutated in-place, got %#v", filters)
	}
}

func TestJSONDotPathFilter_DropCheckAndCompile(t *testing.T) {
	pool := &spyBatch5APool{
		columns: map[string][]string{
			"documents": {"id", "tenant_id", "company_id", "raw_payload", "metadata"},
		},
	}
	repo := NewPostgresEntityRepository(pool)
	ctx := context.Background()

	filters := map[string]any{
		"raw_payload.is_rfq":           true,
		"metadata.suspicious_activity": false,
		"unknown_column":               "x",
	}
	repo.dropUnknownFilterColumns(ctx, "documents", filters)
	if _, ok := filters["raw_payload.is_rfq"]; !ok {
		t.Fatalf("dropUnknownFilterColumns dropped valid dot JSON filter: %#v", filters)
	}
	if _, ok := filters["metadata.suspicious_activity"]; !ok {
		t.Fatalf("dropUnknownFilterColumns dropped valid metadata dot filter: %#v", filters)
	}
	if _, ok := filters["unknown_column"]; ok {
		t.Fatalf("expected plain unknown_column to be dropped: %#v", filters)
	}

	if err := repo.checkJSONPathFilterColumns(ctx, "documents", map[string]any{"raw_payload.is_rfq": true}); err != nil {
		t.Fatalf("checkJSONPathFilterColumns rejected existing raw_payload column: %v", err)
	}
	parts, args, err := buildWhereParts("Document", map[string]any{
		"raw_payload.is_rfq": true,
		"metadata.tier":      map[string]any{"$ieq": "gold"},
	}, 1)
	if err != nil {
		t.Fatalf("buildWhereParts failed: %v", err)
	}
	joined := strings.Join(parts, " AND ")
	if !strings.Contains(joined, "raw_payload @> $") {
		t.Fatalf("expected JSONB containment predicate for raw_payload.is_rfq, got %s (args=%v)", joined, args)
	}
	if !strings.Contains(joined, "(metadata->>'tier')") {
		t.Fatalf("expected text extraction expression for metadata.tier $ieq, got %s", joined)
	}
	if _, _, err := buildWhereParts("Document", map[string]any{"metadata.password": "x"}, 1); err == nil {
		t.Fatal("expected secret dot-path filter to be rejected")
	}
}
