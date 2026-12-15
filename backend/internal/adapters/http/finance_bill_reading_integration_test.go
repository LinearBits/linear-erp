//go:build integration

package http_test

import (
	"context"
	"fmt"
	"math"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestSupplierBillFromAReading saves a supplier bill the way the "Read a
// supplier bill" page does (web/src/modules/finance/finance/lib/billReader.ts):
// a draft purchase invoice of description-only lines that the ERP prices
// itself, found again by the supplier's reference, with the document it was
// read from attached afterwards. The page has no server of its own to be
// tested against, so this holds the finance service to that contract.
func TestSupplierBillFromAReading(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Bill Reading Tenant", "Bill Reading Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"transaction_ledgers", "journals", "invoices", "vendors", "posting_accounts", "chart_of_accounts", "outbox_events", "audit_logs"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	reg.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(crudPort))
	reg.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Config: testutil.Config(), Registry: reg, DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	financeRepo := finrepo.NewRepository(db)
	fin := financeservice.NewService(deps, financeRepo)
	deps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(fin, crudPort))
	registerIntegrationCorePorts(deps)
	deps.Registry.Register(plugincaps.CapFinanceLookup, financemodule.NewFinanceLookupPort(fin, financeRepo, crudPort, nil))

	actx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-clerk", Role: "tenant_admin"})
	must := func(step string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.005 }
	_, err := fin.SeedChartOfAccounts(actx, financetypes.SeedChartOfAccountsRequest{})
	must("seed chart", err)
	supplierID := uuid.NewString()
	_, err = crudPort.Create(actx, "Vendor", map[string]any{"id": supplierID, "tenant_id": tenantID, "company_id": companyID, "name": "Nile Paper Co."})
	must("create supplier", err)

	// Exactly what billPayload sends: no totals, no number, no product ids.
	bill, err := fin.Invoices().Create(actx, map[string]any{
		"invoice_type":         "purchase",
		"status":               "draft",
		"supplier_id":          supplierID,
		"invoice_date":         "2026-11-20",
		"due_at":               "2026-12-20",
		"supplier_invoice_ref": "INV-2041",
		"notes":                "Purchase order PO-77. Terms: Net 30",
		"items": []any{
			map[string]any{"description": "A4 paper, 80 gsm", "quantity": 10, "unit_price": 120.5, "discount": 5},
			map[string]any{"description": "Delivery", "quantity": 1, "unit_price": 95},
		},
	})
	must("save the draft bill", err)
	billID := crud.Stringify(bill["id"])
	if billID == "" || bill["status"] != "draft" || bill["invoice_type"] != "purchase" || crud.Stringify(bill["invoice_number"]) != "" {
		t.Fatalf("saved bill = id %q, status %v, type %v, number %q; want an unnumbered draft purchase invoice", billID, bill["status"], bill["invoice_type"], bill["invoice_number"])
	}
	// The ERP prices the lines: 10 x 120.50 less 5, plus 95.
	subtotal, tax, total := conv.ToFloat64(bill["subtotal"]), conv.ToFloat64(bill["tax"]), conv.ToFloat64(bill["total"])
	if !near(subtotal, 1295) || !near(total, subtotal+tax) || !near(conv.ToFloat64(bill["balance_due"]), total) {
		t.Fatalf("priced at subtotal %v, tax %v, total %v, open %v; want 1295 before tax and nothing paid", subtotal, tax, total, bill["balance_due"])
	}
	if crud.Stringify(bill["supplier_name"]) != "Nile Paper Co." || crud.Stringify(bill["supplier_invoice_ref"]) != "INV-2041" {
		t.Fatalf("supplier on the bill = %q, reference %q", bill["supplier_name"], bill["supplier_invoice_ref"])
	}
	// A draft posts nothing.
	var journals int
	must("count journals", db.QueryRow(ctx, `SELECT count(*) FROM journals WHERE tenant_id = $1`, tenantID).Scan(&journals))
	if journals != 0 {
		t.Fatalf("a draft bill posted %d journals", journals)
	}

	// The document is attached afterwards; the draft and its price stay.
	url := "/api/v1/public/files/" + tenantID + "/" + companyID + "/3f2b8c1e-9a4d-4e6f-8b7a-1c2d3e4f5a6b.pdf?sig=abc"
	_, err = fin.Invoices().Update(actx, billID, map[string]any{"attachments": []any{url}})
	must("attach the document", err)
	stored, err := crudPort.Get(actx, "Invoice", billID)
	must("read the bill back", err)
	if got := fmt.Sprint(stored["attachments"]); got != "["+url+"]" {
		t.Fatalf("attachments = %s, want the document's URL alone", got)
	}
	if stored["status"] != "draft" || !near(conv.ToFloat64(stored["total"]), total) {
		t.Fatalf("after attaching: status %v, total %v; want the same draft", stored["status"], stored["total"])
	}

	// The page looks for a bill already entered under the supplier's reference.
	found, _, err := crudPort.List(actx, "Invoice", map[string]any{
		"invoice_type": "purchase", "supplier_id": supplierID, "supplier_invoice_ref": "INV-2041",
	}, 5, 0)
	must("look for a duplicate", err)
	if len(found) != 1 || crud.Stringify(found[0]["id"]) != billID {
		t.Fatalf("duplicate lookup found %d bills, want the one just saved", len(found))
	}
	none, _, err := crudPort.List(actx, "Invoice", map[string]any{
		"invoice_type": "purchase", "supplier_id": supplierID, "supplier_invoice_ref": "INV-9999",
	}, 5, 0)
	must("look for another reference", err)
	if len(none) != 0 {
		t.Fatalf("a reference nobody entered matched %d bills", len(none))
	}
}
