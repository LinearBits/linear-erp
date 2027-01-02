//go:build integration

package http_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	reportsservice "github.com/LinearBits/linear-erp/internal/modules/reports/service"
	reportstypes "github.com/LinearBits/linear-erp/internal/modules/reports/types"
	taxmodule "github.com/LinearBits/linear-erp/internal/modules/tax"
	taxrepo "github.com/LinearBits/linear-erp/internal/modules/tax/repository"
	taxservice "github.com/LinearBits/linear-erp/internal/modules/tax/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Invoices and bills record their tax per rule (as POS sales do), a
// cancelled invoice's tax is voided, and a tax return is generated from the
// ledger, regenerated while a draft, then filed and approved; its figures are
// never typed in.
func TestTaxEntriesAndGeneratedTaxReturn(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Tax Filing Tenant", "Tax Filing Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"tax_entries", "tax_reports", "invoice_allocations", "transaction_ledgers", "journals", "invoices",
			"customers", "vendors", "tax_rules", "tax_zones", "posting_accounts", "chart_of_accounts", "outbox_events", "audit_logs"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	zoneID, ruleID := uuid.NewString(), uuid.NewString()
	if _, err := db.Exec(ctx, `UPDATE companies SET timezone = 'UTC'
		WHERE tenant_id = $1 AND id = $2`, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE tax_zones SET is_default = false WHERE id = $1`, "flow-tax-zone-"+companyID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO tax_zones (id, tenant_id, company_id, name, is_default) VALUES ($1, $2, $3, 'Home', true)`,
		zoneID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO tax_rules (id, tenant_id, company_id, tax_zone_id, name, rate, priority, is_compound)
		VALUES ($1, $2, $3, $4, 'VAT', 14, 1, false)`, ruleID, tenantID, companyID, zoneID); err != nil {
		t.Fatal(err)
	}

	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	reg.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(crudPort))
	// The tax module with the entity store, so it records tax entries.
	reg.Register(plugincaps.CapTaxCalculation, taxmodule.NewTaxCalculationPort(
		taxservice.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: reg}), taxrepo.NewPostgresRepository(db)), crudPort))
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Config: testutil.Config(), Registry: reg, DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	registerIntegrationCorePorts(deps)
	financeRepo := finrepo.NewRepository(db)
	fin := financeservice.NewService(deps, financeRepo)
	reg.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(fin, crudPort))
	reg.Register(plugincaps.CapFinanceLookup, financemodule.NewFinanceLookupPort(fin, financeRepo, crudPort, nil))
	reports := reportsservice.NewService(deps)
	actx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-accountant", Role: "tenant_admin"})
	must := func(step string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	_, err := fin.SeedChartOfAccounts(actx, financetypes.SeedChartOfAccountsRequest{})
	must("seed chart", err)
	party := func(entity string, row map[string]any) string {
		id := uuid.NewString()
		row["id"], row["tenant_id"], row["company_id"] = id, tenantID, companyID
		_, err := crudPort.Create(actx, entity, row)
		must("create "+entity, err)
		return id
	}
	customerID := party("Customer", map[string]any{"full_name": "Tax Customer"})
	supplierID := party("Vendor", map[string]any{"name": "Tax Supplier"})

	issued := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	issue := func(row map[string]any) string {
		t.Helper()
		row["status"], row["invoice_date"] = "sent", issued
		inv, err := fin.Invoices().Create(actx, row)
		must("issue invoice", err)
		return crud.Stringify(inv["id"])
	}
	line := func(amount float64) []any {
		return []any{map[string]any{"description": "Service", "quantity": 1, "unit_price": amount}}
	}
	invoiceID := issue(map[string]any{"customer_id": customerID, "items": line(1000)})
	cancelledID := issue(map[string]any{"customer_id": customerID, "items": line(200)})
	billID := issue(map[string]any{"invoice_type": "purchase", "supplier_id": supplierID, "items": line(500)})

	entries := func(entityType, id string) (applied, voided float64) {
		t.Helper()
		must("tax entries", db.QueryRow(ctx, `SELECT
				COALESCE(SUM(amount) FILTER (WHERE status = 'applied'), 0)::float8,
				COALESCE(SUM(amount) FILTER (WHERE status = 'voided'), 0)::float8
			FROM tax_entries WHERE tenant_id = $1 AND entity_type = $2 AND entity_id = $3 AND tax_rule_id = $4`,
			tenantID, entityType, id, ruleID).Scan(&applied, &voided))
		return applied, voided
	}
	if a, _ := entries("invoice", invoiceID); a != 140 {
		t.Fatalf("invoice tax entries = %v, want 140 on the VAT rule", a)
	}
	if a, _ := entries("bill", billID); a != 70 {
		t.Fatalf("bill tax entries = %v, want 70 on the VAT rule", a)
	}
	_, err = fin.Invoices().Update(actx, cancelledID, map[string]any{"status": "cancelled"})
	must("cancel invoice", err)
	if a, v := entries("invoice", cancelledID); a != 0 || v != 28 {
		t.Fatalf("cancelled invoice tax entries = applied %v voided %v, want 0 and 28", a, v)
	}

	period := reportsservice.GenerateTaxReportRequest{
		ReportType: "vat_return", PeriodStart: issued, PeriodEnd: time.Now().UTC().Format(time.DateOnly),
	}
	summary, err := reports.GetTaxSummary(actx, reportstypes.ReportRequest{
		TenantID: tenantID, CompanyID: companyID, DateFrom: issued, DateTo: issued,
	})
	must("tax summary on the invoice day", err)
	if summary.InvoiceTaxCollected != 168 {
		t.Fatalf("invoice day includes both sales before today's reversal, got %v collected", summary.InvoiceTaxCollected)
	}
	report, err := reports.GenerateTaxReport(actx, period)
	must("generate", err)
	id := crud.Stringify(report["id"])
	if conv.ToFloat64(report["tax_collected"]) != 140 || conv.ToFloat64(report["tax_paid"]) != 70 ||
		conv.ToFloat64(report["net_tax"]) != 70 || conv.ToFloat64(report["total_sales"]) != 1000 || report["status"] != "draft" {
		t.Fatalf("tax return = %+v, want 140 collected, 70 paid, 70 net, draft", report)
	}
	again, err := reports.GenerateTaxReport(actx, period)
	must("regenerate", err)
	if crud.Stringify(again["id"]) != id {
		t.Fatalf("regenerating a draft made a second return: %v and %v", id, again["id"])
	}
	_, err = fin.ApproveTaxReport(actx, financetypes.TaxReportRequest{ID: id})
	if !apperr.IsConflict(err) {
		t.Fatalf("approving a draft = %v, want a conflict", err)
	}
	_, err = fin.SubmitTaxReport(actx, financetypes.TaxReportRequest{ID: id})
	must("submit", err)
	if _, err := reports.GenerateTaxReport(actx, period); !apperr.IsConflict(err) {
		t.Fatalf("regenerating a filed return = %v, want a conflict", err)
	}
	approved, err := fin.ApproveTaxReport(actx, financetypes.TaxReportRequest{ID: id})
	must("approve", err)
	if approved["status"] != "approved" || math.Abs(conv.ToFloat64(approved["tax_collected"])-140) > 0.001 {
		t.Fatalf("approved return = %+v", approved)
	}
	period.ReportType = "corporate_tax"
	if _, err := reports.GenerateTaxReport(actx, period); apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("unsupported tax report: got %v, want a validation error", err)
	}
}
