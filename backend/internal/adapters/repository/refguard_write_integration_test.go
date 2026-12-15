//go:build integration

package repository_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	entityrepo "github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A customer interaction keys its target through generated columns
// (employee_target_id from entity_type and entity_id). With the key coupled
// the database refuses a missing employee; decoupled (ERP_DECOUPLE_SUITE_FKS)
// the entity API must, on the row as written, on create and on update alike.
func TestWrittenRowsKeepTheirDecoupledKeys(t *testing.T) {
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), "co-"+uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Refguard tenant", "Refguard company")
	bypass := tenant.BypassContext(ctx)
	customerID := "cust-" + uuid.NewString()
	if _, err := pool.Exec(bypass, `INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Refguard customer')`,
		customerID, tenantID, companyID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(bg, `DELETE FROM customer_interactions WHERE company_id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM customers WHERE id = $1`, customerID)
	})

	entities := entityregistry.NewRegistry()
	original := entityregistry.DefaultRegistry()
	entityregistry.SetDefaultRegistryForTest(entities)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(original) })
	entities.Register(entityregistry.EntityDefinition{Name: "CustomerInteraction", TableName: "customer_interactions"})
	refguard.Default().Bind(pool)
	t.Cleanup(func() { refguard.Default().Bind(nil) })

	repo := entityrepo.NewPostgresEntityRepository(pool)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u1"})
	count := func(entityID string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(bypass, `SELECT count(*) FROM customer_interactions WHERE company_id = $1 AND entity_id = $2`,
			companyID, entityID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if _, err := repo.Create(scoped, "CustomerInteraction", map[string]any{
		"entity_type": "employee", "entity_id": "missing-employee", "channel": "note",
	}); err == nil || count("missing-employee") != 0 {
		t.Fatalf("an interaction with a missing employee was created (err %v)", err)
	}

	row, err := repo.Create(scoped, "CustomerInteraction", map[string]any{
		"entity_type": "customer", "entity_id": customerID, "channel": "note",
	})
	if err != nil {
		t.Fatalf("an interaction with an existing customer: %v", err)
	}
	id, _ := row["id"].(string)
	if _, err := repo.Update(scoped, "CustomerInteraction", id, map[string]any{
		"entity_type": "employee", "entity_id": "missing-employee",
	}); err == nil || count("missing-employee") != 0 || count(customerID) != 1 {
		t.Fatalf("an update pointed the interaction at a missing employee (err %v)", err)
	}
}
