//go:build integration

package service

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type exportAllowAllAuthz struct{}

func (exportAllowAllAuthz) Authorize(_ context.Context, _ plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: true}
}
func (exportAllowAllAuthz) CheckPermission(context.Context, string, string) error { return nil }
func (exportAllowAllAuthz) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, nil
}
func (exportAllowAllAuthz) GetPermissions(context.Context, string, string) ([]string, error) {
	return nil, nil
}
func (exportAllowAllAuthz) PassesDataScope(context.Context, string, map[string]any) bool {
	return true
}
func (exportAllowAllAuthz) StripUnpermittedFields(_ context.Context, _ string, data map[string]any, _ string) map[string]any {
	return data
}
func (exportAllowAllAuthz) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	return item
}
func (exportAllowAllAuthz) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}
func (exportAllowAllAuthz) DataScopeType(context.Context, string) string { return "all" }

func TestExport_CustomColumnsAndImportRetryHydration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	rlsPool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	txMgr := postgres.NewTxManager(rlsPool)

	tenantID, companyID, cfID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	t.Cleanup(func() {
		clean := context.Background()
		_, _ = admin.Exec(clean, `DELETE FROM import_histories WHERE tenant_id = $1`, tenantID)
		_, _ = admin.Exec(clean, `DELETE FROM custom_field_definitions WHERE tenant_id = $1`, tenantID)
		_, _ = admin.Exec(clean, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = admin.Exec(clean, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, companyID, "Export Co", "Export Co")

	if _, err := admin.Exec(ctx, `
		INSERT INTO custom_field_definitions (id, tenant_id, company_id, entity_type, field_key, label, field_type)
		VALUES ($1, $2, $3, 'Product', 'color', 'Color', 'text')`,
		cfID, tenantID, companyID,
	); err != nil {
		t.Fatalf("seed custom_field_definitions: %v", err)
	}

	repo := &mockExportRepo{
		listFunc: func(_ context.Context, _ string, _ map[string]any, _, offset int32) ([]map[string]any, int64, error) {
			if offset > 0 {
				return nil, 1, nil
			}
			return []map[string]any{{
				"id":            "prod-1",
				"name":          "Widget",
				"custom_fields": map[string]any{"color": "cobalt"},
			}}, 1, nil
		},
	}
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, exportAllowAllAuthz{})
	deps := depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     repo,
		DB:       rlsPool,
		ReadPool: rlsPool,
		TxMgr:    txMgr,
		Registry: reg,
	})

	svc := NewService(deps, 0)
	// Caller context leaves CompanyID blank while payload names company_id.
	scopedNoCo := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: "u-exp", Role: "tenant_admin"})
	var buf bytes.Buffer
	if err := svc.ExportCSV(scopedNoCo, "Product", map[string]any{"company_id": companyID}, nil, &buf); err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "custom_fields.color") || !strings.Contains(out, "cobalt") {
		t.Fatalf("expected custom_fields.color and cobalt in CSV export, got %q", out)
	}

	// Idempotent ImportService.Create retry must hydrate describe (Mine=true).
	mreg := entityregistry.NewRegistry()
	mreg.Register(entityregistry.EntityDefinition{Name: "ImportHistory", TableName: "import_histories"})
	mreg.Register(entityregistry.EntityDefinition{Name: "Customer", TableName: "customers"})
	prevReg := entityregistry.DefaultRegistry()
	entityregistry.SetDefaultRegistryForTest(mreg)
	entitypolicy.RegisterEntitySupport("ImportHistory", entitypolicy.SupportImplemented)
	entitypolicy.RegisterEntitySupport("Customer", entitypolicy.SupportImplemented)
	t.Cleanup(func() {
		entityregistry.SetDefaultRegistryForTest(prevReg)
		entitypolicy.UnregisterEntitySupport("ImportHistory")
		entitypolicy.UnregisterEntitySupport("Customer")
	})
	entitypolicy.Register("ImportHistory", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})
	entitypolicy.Register("Customer", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, Archivable: true})

	impRepo := testutil.NewMockEntityRepository()
	impDeps := depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     crud.NewCRUDPort(impRepo),
		DB:       rlsPool,
		ReadPool: rlsPool,
		TxMgr:    txMgr,
		Registry: reg,
	})
	impSvc := NewImportService(impDeps, rlsPool)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u-imp", Role: "tenant_admin"})
	req := NewImport{
		Entity:     "Customer",
		FileName:   "customers.csv",
		TotalRows:  2,
		OnMatch:    matchAdd,
		RequestKey: "key-" + uuid.NewString(),
	}
	first, err := impSvc.Create(scoped, req)
	if err != nil {
		t.Fatalf("first Create: %v", err)
	}
	retry, err := impSvc.Create(scoped, req)
	if err != nil {
		t.Fatalf("retry Create: %v", err)
	}
	if retry.ID != first.ID || !first.Mine || !retry.Mine {
		t.Fatalf("retry = %+v (first=%+v), want identical ID and Mine=true", retry, first)
	}
}
