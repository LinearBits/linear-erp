package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type jsonScanRow struct {
	data map[string]any
	err  error
}

func (r jsonScanRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	raw, err := json.Marshal(r.data)
	if err != nil {
		return err
	}
	ptr, ok := dest[0].(*[]byte)
	if !ok {
		return errors.New("expected *[]byte dest")
	}
	*ptr = raw
	return nil
}

func TestGet_MockPool_ReturnsScopedRow(t *testing.T) {
	const entity = "fake_get_entity"
	const table = "fake_get_entities"
	const id = "11111111-1111-1111-1111-111111111111"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})

	repo := &PostgresEntityRepository{
		db: &recordingPool{
			queryRow: jsonScanRow{data: map[string]any{
				"id":         id,
				"tenant_id":  "t1",
				"company_id": "c1",
				"name":       "Widget",
			}},
		},
	}
	seedTestTableColumns(repo, table, "id", "tenant_id", "company_id", "name")

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t1",
		CompanyID: "c1",
		Role:      "manager",
	})
	got, err := repo.Get(ctx, entity, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got["name"] != "Widget" {
		t.Fatalf("got %#v", got)
	}
}

func TestGet_MockPool_NotFound(t *testing.T) {
	const entity = "fake_get_missing_entity"
	const table = "fake_get_missing_entities"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})

	repo := &PostgresEntityRepository{
		db: &recordingPool{queryRow: jsonScanRow{err: pgx.ErrNoRows}},
	}
	seedTestTableColumns(repo, table, "id", "tenant_id", "company_id")

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t1",
		CompanyID: "c1",
		Role:      "manager",
	})
	_, err := repo.Get(ctx, entity, "11111111-1111-1111-1111-111111111111")
	if err == nil {
		t.Fatal("expected not found")
	}
}

func TestGet_RejectsMalformedIDBeforeQuery(t *testing.T) {
	const entity = "fake_get_invalid_entity"
	const table = "fake_get_invalid_entities"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})

	repo := &PostgresEntityRepository{db: &recordingPool{}}

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t1",
		CompanyID: "c1",
		Role:      "manager",
	})
	_, err := repo.Get(ctx, entity, "not an id")
	if err == nil || !strings.Contains(err.Error(), "valid entity ID") {
		t.Fatalf("expected invalid entity id error, got %v", err)
	}
}
