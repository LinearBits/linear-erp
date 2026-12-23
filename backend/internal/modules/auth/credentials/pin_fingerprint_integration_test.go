//go:build integration

package credentials

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformidentity "github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// employees_pos_pin_fingerprint_uidx refuses a PIN a working colleague in the
// same company holds, and the refusal reaches the caller as a conflict
// through the entity repository. A leaver's PIN, or one in another company,
// does not count.
func TestChangeEmployeePIN_UniquePerCompanyInPostgres(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)

	original := entityregistry.DefaultRegistry()
	registry := entityregistry.NewRegistry()
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(original) })
	registry.Register(entityregistry.EntityDefinition{Name: "Employee", TableName: "employees"})
	entitypolicy.Register("Employee", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})

	tenantID, c1, c2 := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, c1, "PIN uniqueness", "PIN one")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, c2, "PIN uniqueness", "PIN two")
	emp := map[string]string{"a": uuid.NewString(), "b": uuid.NewString(), "other": uuid.NewString()}
	for name, id := range emp {
		company := c1
		if name == "other" {
			company = c2
		}
		if _, err := pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name, pos_role) VALUES ($1, $2, $3, $4, 'Test', 'cashier')`, id, tenantID, company, name); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM employees WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(bg, `DELETE FROM companies WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	port := crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool))
	svc := newTestService(t, Deps{CRUD: port, HR: secretlessHR{plugincaps.NewCRUDHRLookup(port)},
		PINFingerprintKeys: [][]byte{[]byte("0123456789abcdef0123456789abcdef"), []byte("fedcba9876543210fedcba9876543210")}})
	in := func(company string) context.Context {
		return tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: company, UserID: "mgr", Role: "tenant_admin"})
	}

	if err := svc.ChangeEmployeePINDirect(in(c1), emp["a"], "", "4821"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ChangeEmployeePINDirect(in(c1), emp["b"], "", "4821"); !apperr.IsConflict(err) {
		t.Fatalf("a colleague's PIN: err = %v, want conflict", err)
	}
	if err := svc.ChangeEmployeePINDirect(in(c2), emp["other"], "", "4821"); err != nil {
		t.Fatalf("the same PIN in another company: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE employees SET employment_status = 'terminated' WHERE id = $1`, emp["a"]); err != nil {
		t.Fatal(err)
	}
	if err := svc.ChangeEmployeePINDirect(in(c1), emp["b"], "", "4821"); err != nil {
		t.Fatalf("a leaver's PIN: %v", err)
	}

	// b's PIN as it was stored under a key that is being replaced: the index
	// does not see it, the service does.
	if _, err := pool.Exec(ctx, `UPDATE employees SET pos_pin_fingerprint = $2 WHERE id = $1`, emp["b"],
		platformidentity.PINFingerprint([]byte("fedcba9876543210fedcba9876543210"), tenantID, "4821")); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE employees SET employment_status = 'active' WHERE id = $1`, emp["a"]); err != nil {
		t.Fatal(err)
	}
	if err := svc.ChangeEmployeePINDirect(in(c1), emp["a"], "", "4821"); !apperr.IsConflict(err) {
		t.Fatalf("a colleague's PIN under the previous key: err = %v, want conflict", err)
	}
}
