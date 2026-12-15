package repository

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type updateCapturePool struct {
	lastSQL  string
	lastArgs []any
	execTag  pgconn.CommandTag
}

func (p *updateCapturePool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errNotImplementedRecording
}

func (p *updateCapturePool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.lastSQL = sql
	p.lastArgs = append([]any{}, args...)
	return jsonScanRow{data: map[string]any{
		"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "Updated",
	}}
}

func (p *updateCapturePool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.lastSQL = sql
	p.lastArgs = append([]any{}, args...)
	return p.execTag, nil
}

func (p *updateCapturePool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errNotImplementedRecording
}

func (p *updateCapturePool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

func TestUpdate_EmptyPayload_FetchesViaGet(t *testing.T) {
	const entity = "fake_update_get_entity"
	const table = "fake_update_get_entities"
	const id = "11111111-1111-1111-1111-111111111111"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})

	pool := &updateCapturePool{}
	repo := &PostgresEntityRepository{db: pool}
	seedTestTableColumns(repo, table, "id", "tenant_id", "company_id", "name")

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", Role: "manager",
	})
	got, err := repo.Update(ctx, entity, id, map[string]any{})
	if err != nil {
		t.Fatalf("Update empty payload: %v", err)
	}
	if got["name"] != "Updated" {
		t.Fatalf("got %#v", got)
	}
}
