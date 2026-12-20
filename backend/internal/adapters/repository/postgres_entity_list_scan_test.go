package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type listRecordingPool struct {
	recordingPool
	listSQL  string
	listArgs []any
}

func (p *listRecordingPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "information_schema.columns") {
		return p.recordingPool.Query(ctx, sql, args...)
	}
	p.listSQL, p.listArgs = sql, args
	return nil, errNotImplementedRecording
}

func TestListPageCapLiftsOnlyForAScan(t *testing.T) {
	const entity = "fake_scan_entity"
	const table = "fake_scan_entities"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})

	scoped := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", Role: "manager",
	})
	for _, tc := range []struct {
		name  string
		ctx   context.Context
		limit int32
		want  string
	}{
		{"plain list keeps its cap", scoped, pagination.ScanPageSize, "LIMIT 1000 OFFSET 40"},
		{"scan reads its whole page", pagination.WithScan(scoped), pagination.ScanPageSize, "LIMIT 10000 OFFSET 40"},
		{"scan page is bounded", pagination.WithScan(scoped), 5 * pagination.ScanPageSize, "LIMIT 10000 OFFSET 40"},
		{"scan asking for less gets less", pagination.WithScan(scoped), 7, "LIMIT 7 OFFSET 40"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := &listRecordingPool{}
			repo := &PostgresEntityRepository{db: pool}
			seedTestTableColumns(repo, table, "id", "tenant_id", "company_id", "name")
			_, _, _ = repo.List(tc.ctx, entity, map[string]any{"__skip_total": true}, tc.limit, 40)
			if !strings.Contains(pool.listSQL, tc.want) {
				t.Fatalf("list SQL = %q, want %q written into it", pool.listSQL, tc.want)
			}
			for _, arg := range pool.listArgs {
				if _, number := arg.(int); number {
					t.Fatalf("list args = %v, want the page in the statement and not bound", pool.listArgs)
				}
			}
		})
	}
}
