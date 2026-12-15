package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestInjectGlobalEntityTenantOnCreate_ForcesTenantForGlobalEntity(t *testing.T) {
	const entity = "fake_global_inject_entity"
	const table = "fake_global_inject_entities"
	entitypolicy.Register(entity, entitypolicy.Behavior{Global: true, TenantScoped: true})
	payload := map[string]any{"name": "Petty cash"}
	scope := tenant.Scope{TenantID: "t-tenant", CompanyID: "c1", Role: "tenant_admin"}
	repo := &PostgresEntityRepository{}
	seedTestTableColumns(repo, table, "id", "tenant_id")
	repo.injectGlobalEntityTenantOnCreate(context.Background(), table, entity, payload, scope)
	if payload["tenant_id"] != "t-tenant" {
		t.Fatalf("expected tenant_id injected, got %v", payload["tenant_id"])
	}
}

func TestInjectGlobalEntityTenantOnCreate_SkipsTableWithoutTenantColumn(t *testing.T) {
	const entity = "fake_global_without_tenant_column"
	const table = "fake_global_without_tenant_columns"
	entitypolicy.Register(entity, entitypolicy.Behavior{Global: true})
	payload := map[string]any{"name": "Shared template"}
	scope := tenant.Scope{TenantID: "t-tenant", CompanyID: "c1", Role: "tenant_admin"}
	repo := &PostgresEntityRepository{}
	seedTestTableColumns(repo, table, "id")
	repo.injectGlobalEntityTenantOnCreate(context.Background(), table, entity, payload, scope)
	if _, exists := payload["tenant_id"]; exists {
		t.Fatalf("tenant_id must not be injected for a table without that column: %v", payload)
	}
}

func TestCreate_GlobalEntityInjectsTenantID(t *testing.T) {
	const entity = "fake_global_create_entity"
	const table = "fake_global_create_entities"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})
	entitypolicy.Register(entity, entitypolicy.Behavior{
		Global:        true,
		TenantScoped:  true,
		CompanyScoped: true,
	})

	pool := &insertCapturePool{}
	repo := &PostgresEntityRepository{db: pool}
	seedTestTableColumns(repo, table, "id", "name", "tenant_id", "company_id", "status", "created_at", "updated_at")

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t-tenant",
		CompanyID: "c1",
		UserID:    "u1",
		Role:      "tenant_admin",
	})
	got, err := repo.Create(ctx, entity, map[string]any{"name": "Reason A"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if got["tenant_id"] != "t-tenant" {
		t.Fatalf("expected tenant_id in returned row, got %v", got["tenant_id"])
	}
	if !strings.Contains(pool.lastSQL, "INSERT INTO fake_global_create_entities") {
		t.Fatalf("expected insert SQL, got %q", pool.lastSQL)
	}
	found := false
	for _, arg := range pool.lastArgs {
		if arg == "t-tenant" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected tenant_id in insert args, got %v", pool.lastArgs)
	}
}

func TestCreate_GlobalEntityWithoutTenantColumnPersists(t *testing.T) {
	const entity = "fake_global_create_without_tenant_column"
	const table = "fake_global_create_without_tenant_columns"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})
	entitypolicy.Register(entity, entitypolicy.Behavior{Global: true})

	pool := &insertCapturePool{}
	repo := &PostgresEntityRepository{db: pool}
	seedTestTableColumns(repo, table, "id", "name", "status", "created_at", "updated_at")

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t-tenant",
		CompanyID: "c1",
		UserID:    "u1",
		Role:      "tenant_admin",
	})
	if _, err := repo.Create(ctx, entity, map[string]any{"name": "Shared template"}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if strings.Contains(pool.lastSQL, "tenant_id") {
		t.Fatalf("tenant_id must not appear in insert for a table without that column: %q", pool.lastSQL)
	}
}

func TestCreate_RejectsUnknownFormColumns(t *testing.T) {
	const entity = "fake_unknown_column_entity"
	const table = "fake_unknown_column_entities"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})

	pool := &insertCapturePool{}
	repo := &PostgresEntityRepository{db: pool}
	seedTestTableColumns(repo, table, "id", "name", "company_id", "status", "created_at", "updated_at")

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t-tenant",
		CompanyID: "c1",
		UserID:    "u1",
		Role:      "tenant_admin",
	})
	_, err := repo.Create(ctx, entity, map[string]any{
		"name":              "Valid",
		"nonexistent_field": "drops silently without guard",
	})
	if err == nil {
		t.Fatal("expected BadRequest when unknown form columns would be dropped")
	}
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperr.CodeBadRequest {
		t.Fatalf("expected BadRequest, got %v", err)
	}
	if !strings.Contains(appErr.Message, "nonexistent_field") {
		t.Fatalf("expected stripped field in error, got %q", appErr.Message)
	}
}

func TestUpdate_ProductCompanyMove_RejectsForeignCompany(t *testing.T) {
	repo := &PostgresEntityRepository{db: &recordingPool{queryRow: errScanRow{err: pgx.ErrNoRows}}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t1",
		CompanyID: "c1",
		UserID:    "u1",
		Role:      "tenant_admin",
	})
	_, err := repo.Update(ctx, "product", "prod-1", map[string]any{"company_id": "c-other"})
	if err == nil {
		t.Fatal("expected forbidden error for foreign company move")
	}
	if !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestValidateCompanyBelongsToTenant_AllowsMatchingCompany(t *testing.T) {
	repo := &PostgresEntityRepository{db: &recordingPool{queryRow: errScanRow{err: nil}}}
	ctx := context.Background()
	if err := repo.validateCompanyBelongsToTenant(ctx, "c1", "t1"); err != nil {
		t.Fatalf("expected matching company to pass, got %v", err)
	}
}

type insertCapturePool struct {
	lastSQL  string
	lastArgs []any
}

func (p *insertCapturePool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("not implemented")
}

func (p *insertCapturePool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("not implemented")
}

func (p *insertCapturePool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.lastSQL = sql
	p.lastArgs = append([]any{}, args...)
	return insertJSONRow{tenantID: "t-tenant", name: "Reason A"}
}

func (p *insertCapturePool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("not implemented")
}

func (p *insertCapturePool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

type insertJSONRow struct {
	tenantID string
	name     string
}

func (r insertJSONRow) Scan(dest ...any) error {
	raw, err := json.Marshal(map[string]any{
		"id":         "new-id",
		"name":       r.name,
		"tenant_id":  r.tenantID,
		"company_id": "c1",
		"status":     "active",
	})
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

type errScanRow struct {
	err error
}

func TestCoerceWholeNumber_IntegerColumns(t *testing.T) {
	if got := coerceWholeNumber(float64(12)); got != int64(12) {
		t.Fatalf("whole float = %T(%v), want int64(12)", got, got)
	}
	if got := coerceWholeNumber(12.5); got != 12.5 {
		t.Fatalf("fractional float changed: %#v", got)
	}
}

func (r errScanRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) > 0 {
		if ptr, ok := dest[0].(*string); ok {
			*ptr = "c1"
		}
	}
	return nil
}
