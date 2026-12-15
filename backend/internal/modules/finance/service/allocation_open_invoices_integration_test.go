//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestOpenInvoiceAllocationDoesNotWaitForDraftWrites(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, customerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	draftID, sentID := "draft-"+uuid.NewString(), "sent-"+uuid.NewString()
	t.Cleanup(func() {
		cleanup := context.Background()
		_, _ = pool.Exec(cleanup, `DELETE FROM invoices WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM customers WHERE id = $1`, customerID)
		_, _ = pool.Exec(cleanup, `DELETE FROM tax_zones WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanup, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Allocation test", "Allocation test")
	if _, err := pool.Exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name)
		VALUES ($1, $2, $3, 'Allocation Customer')`, customerID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO invoices
		(id, tenant_id, company_id, customer_id, invoice_number, invoice_type, status, total, amount_paid, balance_due)
		VALUES ($1, $3, $4, $5, $1, 'sales', 'draft', 20, 0, 20), ($2, $3, $4, $5, $2, 'sales', 'sent', 30, 0, 30)`,
		draftID, sentID, tenantID, companyID, customerID); err != nil {
		t.Fatal(err)
	}
	editor, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = editor.Rollback(context.Background()) }()
	if _, err := editor.Exec(ctx, `SELECT id FROM invoices WHERE id = $1 FOR UPDATE`, draftID); err != nil {
		t.Fatal(err)
	}
	registry := entityregistry.NewRegistry()
	var invoiceSchema string
	if err := pool.QueryRow(ctx, `SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.oid = to_regclass('invoices')`).Scan(&invoiceSchema); err != nil {
		t.Fatal(err)
	}
	registry.Register(entityregistry.EntityDefinition{Name: "Invoice", Schema: invoiceSchema, TableName: "invoices"})
	original := entityregistry.DefaultRegistry()
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(original) })
	entitypolicy.Register("Invoice", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})
	txMgr := postgres.NewTxManager(pool)
	svc := &DefaultService{invoices: crud.NewBaseServiceFromDeps[types.Invoice](crud.EntityConfig{EntityName: "Invoice"},
		depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)), TxMgr: txMgr}))}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "tenant_admin"})
	settlement, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	var rows []map[string]any
	err = txMgr.WithTx(settlement, func(txCtx context.Context, _ db.Tx) (err error) {
		rows, err = svc.listOpenInvoicesForUpdate(txCtx, tenantID, companyID, "customer_id", customerID, "sales")
		return err
	})
	if err != nil || len(rows) != 1 || rows[0]["id"] != sentID {
		t.Fatalf("locked invoices: %v, want only %s without waiting on %s: %v", rows, sentID, draftID, err)
	}
}
