//go:build integration

package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type realTaxReportStore struct {
	*mockEntityRepo
	store plugincaps.CRUDPort
}

func (r realTaxReportStore) ListWithCursor(ctx context.Context, entity string, filters map[string]any, limit int32, cursor string) ([]map[string]any, int64, int64, error) {
	if entity == "Invoice" {
		tx := db.TxFromContext(ctx)
		if tx == nil {
			return nil, 0, 0, fmt.Errorf("invoice tax bases read outside the tax report transaction")
		}
		var isolation string
		if err := tx.QueryRow(ctx, `SHOW transaction_isolation`).Scan(&isolation); err != nil {
			return nil, 0, 0, err
		}
		if isolation != "serializable" {
			return nil, 0, 0, fmt.Errorf("invoice tax bases read at %s isolation", isolation)
		}
	}
	return r.mockEntityRepo.ListWithCursor(ctx, entity, filters, limit, cursor)
}

func (r realTaxReportStore) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return r.store.ListForUpdate(ctx, entity, filters, limit, offset)
}

func (r realTaxReportStore) Update(ctx context.Context, entity, id string, payload map[string]any) (map[string]any, error) {
	return r.store.Update(ctx, entity, id, payload)
}

func TestGenerateTaxReportUsesPostgresCalendarRanges(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, reportID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM tax_reports WHERE id = $1`, reportID)
		_, _ = pool.Exec(cleanup, `DELETE FROM tax_zones WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Tax filing audit", "Tax filing audit")
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "tenant_admin"})
	if _, err := pool.Exec(ctx, `INSERT INTO tax_reports
		(id, tenant_id, company_id, report_code, report_type, status, period_start, period_end)
		VALUES ($1, $2, $3, 'LOCAL-PERIOD', 'vat_return', 'draft', '2026-10-01 23:30:00', '2026-10-31 23:30:00')`,
		reportID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	registry := entityregistry.NewRegistry()
	var reportSchema string
	if err := pool.QueryRow(ctx, `SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.oid = to_regclass('tax_reports')`).Scan(&reportSchema); err != nil {
		t.Fatal(err)
	}
	registry.Register(entityregistry.EntityDefinition{Name: "TaxReport", Schema: reportSchema, TableName: "tax_reports"})
	original := entityregistry.DefaultRegistry()
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(original) })
	entitypolicy.Register("TaxReport", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})
	deps := reportsTestDeps(realTaxReportStore{newMockRepo(), crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool))})
	deps.TxMgr = postgres.NewTxManager(pool)
	got, err := NewService(deps).GenerateTaxReport(ctx, GenerateTaxReportRequest{
		ReportType: "vat_return", PeriodStart: "2026-10-01", PeriodEnd: "2026-10-31",
	})
	if err != nil || got["id"] != reportID {
		t.Fatalf("refreshed %v, want %s: %v", got, reportID, err)
	}
}
