//go:build integration

package http_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	templatesrepo "github.com/LinearBits/linear-erp/internal/modules/templates/repository"
	templateservice "github.com/LinearBits/linear-erp/internal/modules/templates/service"
	templatetypes "github.com/LinearBits/linear-erp/internal/modules/templates/types"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestPrintDocuments prints a stored invoice with the standard layout and a
// purchase order with the company's default template, on the real schema.
func TestPrintDocuments(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Print Tenant", "Print Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"templates", "template_partials", "purchase_order_items", "purchase_orders", "vendors", "invoices", "customers"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	customerID, invoiceID, vendorID, poID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	mustExec(`INSERT INTO customers (id, tenant_id, company_id, full_name, email) VALUES ($1, $2, $3, 'Amal Hassan', 'amal@example.com')`, customerID, tenantID, companyID)
	mustExec(`INSERT INTO invoices (id, tenant_id, company_id, customer_id, invoice_number, status, currency, subtotal, tax, total, amount_paid, balance_due, items)
		VALUES ($1, $2, $3, $4, 'INV-PRINT-1', 'sent', 'KWD', 100, 5, 105, 0, 105,
		'[{"product_name":"Basmati rice","quantity":2,"unit_price":50,"subtotal":100,"tax_amount":5}]')`, invoiceID, tenantID, companyID, customerID)
	mustExec(`INSERT INTO vendors (id, tenant_id, company_id, name, status) VALUES ($1, $2, $3, 'Nile Supplies', 'active')`, vendorID, tenantID, companyID)
	mustExec(`INSERT INTO purchase_orders (id, tenant_id, company_id, supplier_id, order_number, status, currency, subtotal, tax_total, total)
		VALUES ($1, $2, $3, $4, 'PO-PRINT-1', 'draft', 'EGP', 300, 42, 342)`, poID, tenantID, companyID, vendorID)
	mustExec(`INSERT INTO purchase_order_items (id, tenant_id, company_id, purchase_order_id, description, quantity, unit_price, tax_amount, line_total)
		VALUES ($1, $2, $3, $4, 'Olive oil 1 L', 2, 150, 42, 300)`, uuid.NewString(), tenantID, companyID, poID)

	entityRepo := repository.NewPostgresEntityRepository(db)
	port := crud.NewCRUDPort(entityRepo)
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	svc := templateservice.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: port, Registry: reg, DB: db}), templatesrepo.NewRepository(db, port), templateengine.NewPartialRegistry())
	actx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-printer", Role: "tenant_admin"})

	inv, err := svc.RenderDocument(actx, templatetypes.RenderDocumentRequest{Category: "invoice", EntityID: invoiceID})
	if err != nil {
		t.Fatalf("print invoice: %v", err)
	}
	for _, want := range []string{"Invoice INV-PRINT-1", "Print Co", "Amal Hassan", "Basmati rice", "105.000 KWD"} {
		if !strings.Contains(inv.HTML, want) {
			t.Fatalf("invoice lacks %q:\n%s", want, inv.HTML)
		}
	}

	if _, err := svc.Create(actx, map[string]any{
		"name": "Our PO", "category": "purchase_order", "is_default": true, "is_active": true,
		"content": `<h1>{{document.title}} {{document.number}} for {{party.name}}</h1>{{#each lines}}<p>{{name}} {{formatCurrency amount ../document.currency}}</p>{{/each}}`,
	}); err != nil {
		t.Fatalf("save purchase order template: %v", err)
	}
	po, err := svc.RenderDocument(actx, templatetypes.RenderDocumentRequest{Category: "purchase_order", EntityID: poID})
	if err != nil {
		t.Fatalf("print purchase order: %v", err)
	}
	if !strings.Contains(po.HTML, "Purchase order PO-PRINT-1 for Nile Supplies") || !strings.Contains(po.HTML, "Olive oil 1 L 300.00 EGP") || po.TemplateID == "" {
		t.Fatalf("purchase order = %+v", po)
	}
}
