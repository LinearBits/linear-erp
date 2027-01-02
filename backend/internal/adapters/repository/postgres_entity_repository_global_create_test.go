package repository

import (
	"context"
	"encoding/json"
	"errors"
	"math"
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
	if !strings.Contains(pool.lastSQL, `INSERT INTO "fake_global_create_entities"`) {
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

// A generic update never moves a product or variant to another company: the
// product move checks stock and records first.
func TestUpdate_ProductCompanyMove_IsRefused(t *testing.T) {
	pool := &recordingPool{queryRow: boolScanRow{value: true}}
	repo := &PostgresEntityRepository{db: pool}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t1",
		CompanyID: "c1",
		UserID:    "u1",
		Role:      "tenant_admin",
	})
	_, err := repo.Update(ctx, "product", "prod-1", map[string]any{"company_id": "c-other"})
	if !errors.Is(err, errCompanyMove) {
		t.Fatalf("Update = %v, want the company move refusal", err)
	}
	for _, sql := range pool.querySQL {
		if strings.HasPrefix(strings.TrimSpace(sql), "UPDATE") {
			t.Fatalf("the product was written: %s", sql)
		}
	}
}

func TestRefuseCompanyMove(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"})
	cases := []struct {
		name      string
		entity    string
		payload   map[string]any
		elsewhere bool
		wantErr   bool
		wantQuery bool
	}{
		{"product to another company", "product", map[string]any{"company_id": "c2"}, true, true, true},
		{"variant to another company", "productvariant", map[string]any{"company_id": "c2"}, true, true, true},
		{"product kept in its company", "product", map[string]any{"company_id": "c1", "name": "x"}, false, false, true},
		{"product without company_id", "product", map[string]any{"name": "x"}, false, false, false},
		{"other entities drop company_id instead", "customer", map[string]any{"company_id": "c2"}, true, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pool := &recordingPool{queryRow: boolScanRow{value: c.elsewhere}}
			repo := &PostgresEntityRepository{db: pool}
			err := repo.refuseCompanyMove(ctx, "products", c.entity, []string{"p1", "p2"}, c.payload)
			if (err != nil) != c.wantErr {
				t.Fatalf("refuseCompanyMove = %v, want error %v", err, c.wantErr)
			}
			if (len(pool.querySQL) > 0) != c.wantQuery {
				t.Fatalf("queries = %v, want a query %v", pool.querySQL, c.wantQuery)
			}
			if c.wantQuery && !strings.Contains(pool.querySQL[0], "tenant_id = $") {
				t.Fatalf("the check must only see rows of the caller's scope: %s", pool.querySQL[0])
			}
		})
	}
}

type boolScanRow struct{ value bool }

func (r boolScanRow) Scan(dest ...any) error {
	if len(dest) != 1 {
		return errors.New("expected one destination")
	}
	ptr, ok := dest[0].(*bool)
	if !ok {
		return errors.New("expected *bool dest")
	}
	*ptr = r.value
	return nil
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

func TestCoerceWholeNumber_IntegerColumns(t *testing.T) {
	if got := coerceWholeNumber(float64(12)); got != int64(12) {
		t.Fatalf("whole float = %T(%v), want int64(12)", got, got)
	}
	if got := coerceWholeNumber(12.5); got != 12.5 {
		t.Fatalf("fractional float changed: %#v", got)
	}
	if got := coerceWholeNumber(float64(math.MinInt64)); got != int64(math.MinInt64) {
		t.Fatalf("minimum integer changed: %T(%v)", got, got)
	}
	const firstOverflow = float64(1 << 63)
	if got := coerceWholeNumber(firstOverflow); got != firstOverflow {
		t.Fatalf("overflowing number coerced to %T(%v)", got, got)
	}
}

func TestBuildInsertPartsKeepsValuesInColumnOrder(t *testing.T) {
	t.Parallel()
	payload := map[string]any{"qty": 3.0, "code": "A", "price": 1.5}
	cols, vals, args, err := buildInsertParts(payload)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(cols, ",") != "code,price,qty" || strings.Join(vals, ",") != "$1,$2,$3" ||
		len(args) != 3 || args[0] != "A" || args[1] != 1.5 || args[2] != int64(3) {
		t.Fatalf("columns %v, placeholders %v, arguments %#v", cols, vals, args)
	}
}
