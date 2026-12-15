//go:build integration

package crud_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type failAfterEnqueue struct{ writer events.OutboxWriter }

func (o failAfterEnqueue) Enqueue(ctx context.Context, event events.Event) error {
	if err := o.writer.Enqueue(ctx, event); err != nil {
		return err
	}
	return errors.New("injected failure after outbox insert")
}

func TestLifecycleAndRepeatedUpdateOutboxIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	originalRegistry := entityregistry.DefaultRegistry()
	registry := entityregistry.NewRegistry()
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(originalRegistry) })
	registry.Register(entityregistry.EntityDefinition{Name: "Product", TableName: "products"})
	registry.Register(entityregistry.EntityDefinition{Name: "Invoice", TableName: "invoices"})
	entitypolicy.Register("Product", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, Archivable: true})
	entitypolicy.Register("Invoice", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true, Voidable: true})
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	productID, invoiceID, customerID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Lifecycle audit", "Lifecycle audit")
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "admin"})
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM event_outbox WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM products WHERE id = $1`, productID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM invoices WHERE id = $1`, invoiceID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM customers WHERE id = $1`, customerID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	_, err := pool.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Original')`, productID, tenantID, companyID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Lifecycle customer')`, customerID, tenantID, companyID)
	require.NoError(t, err)
	// A draft as finance saves it: a customer's, priced, nothing paid.
	_, err = pool.Exec(ctx, `INSERT INTO invoices (id, tenant_id, company_id, customer_id, invoice_number, status, total, amount_paid, balance_due)
		VALUES ($1, $2, $3, $4, $1, 'draft', 0, 0, 0)`, invoiceID, tenantID, companyID, customerID)
	require.NoError(t, err)
	repo := crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool))
	txManager := postgres.NewTxManager(pool)
	writer := outbox.NewPostgresOutbox(pool)
	service := func(entity string, fail bool) *crud.CRUDService {
		var eventWriter events.OutboxWriter = writer
		if fail {
			eventWriter = failAfterEnqueue{writer}
		}
		return crud.NewCRUDService(crud.EntityConfig{EntityName: entity, EventUpdated: events.ProductUpdated}, repo, nil, nil, eventWriter, txManager)
	}
	count := func() int {
		var n int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_outbox WHERE tenant_id = $1`, tenantID).Scan(&n))
		return n
	}
	for _, action := range []string{"archive", "restore", "void"} {
		t.Run(action+"/rollback", func(t *testing.T) {
			_, err := pool.Exec(ctx, `UPDATE products SET archived = $2 WHERE id = $1`, productID, action == "restore")
			require.NoError(t, err)
			switch action {
			case "archive":
				_, err = service("Product", true).Archive(ctx, productID)
			case "restore":
				_, err = service("Product", true).Restore(ctx, productID)
			case "void":
				_, err = service("Invoice", true).Void(ctx, invoiceID)
			}
			require.ErrorContains(t, err, "injected failure after outbox insert")
			var archived bool
			var status string
			require.NoError(t, pool.QueryRow(ctx, `SELECT archived FROM products WHERE id = $1`, productID).Scan(&archived))
			require.Equal(t, action == "restore", archived)
			require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM invoices WHERE id = $1`, invoiceID).Scan(&status))
			require.Equal(t, "draft", status)
			require.Zero(t, count())
		})
	}
	for _, name := range []string{"First", "Second"} {
		_, err := service("Product", false).Update(ctx, productID, map[string]any{"name": name})
		require.NoError(t, err)
	}
	require.Equal(t, 2, count(), "both committed updates must reach the outbox")
	for i := 0; i < 2; i++ {
		_, err := service("Product", false).Archive(ctx, productID)
		require.NoError(t, err)
		_, err = service("Product", false).Restore(ctx, productID)
		require.NoError(t, err)
	}
	require.Equal(t, 6, count(), "repeated archive/restore cycles must each emit events")
}
