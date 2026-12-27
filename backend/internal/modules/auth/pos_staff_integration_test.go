//go:build integration

package auth

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A till staff member whose PIN is refused is not created at all: retrying
// with another PIN used to leave one account per attempt.
func TestCreatePosStaff_RefusedPINLeavesNoAccount(t *testing.T) {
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
	entitywire.ManifestEntitiesInto([]pluginkit.Manifest{authManifest}, registry)
	registry.Register(entityregistry.EntityDefinition{Name: "Employee", TableName: "employees"})
	entitypolicy.Register("Employee", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})
	// HR's settings say whether a new employee gets a number.
	registry.Register(entityregistry.EntityDefinition{Name: "SystemSetting", TableName: "system_settings"})
	entitypolicy.Register("SystemSetting", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "POS staff", "POS staff")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"user_roles", "employees", "workspace_members", "companies"} {
			_, _ = pool.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id::text = $1`, tenantID)
		}
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id::text = $1`, tenantID)
	})

	userRepo := authrepo.NewUserRepository(pool)
	deps := testDeps(crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)), userRepo, nil)
	deps.DB, deps.ReadPool, deps.TxMgr = pool, pool, postgres.NewTxManager(pool)
	deps.Config.EncryptionKey = []byte("0123456789abcdef0123456789abcdef")
	svc := NewServices(deps, userRepo)
	admin := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "pos-staff-admin", Role: "tenant_admin"})
	create := func(name, pin string) error {
		_, err := svc.Users.CreatePosStaff(admin, types.CreatePosStaffRequest{FullName: name}, func(ctx context.Context, employeeID string) error {
			return svc.Credentials.ChangeEmployeePINDirect(ctx, employeeID, "", pin)
		})
		return err
	}

	if err := create("Omar Test", "4821"); err != nil {
		t.Fatal(err)
	}
	if err := create("Ana Test", "4821"); !apperr.IsConflict(err) {
		t.Fatalf("a PIN in use: err = %v, want conflict", err)
	}
	for table, want := range map[string]int{"employees": 1, "workspace_members": 1, "user_roles": 1} {
		var got int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE tenant_id::text = $1`, tenantID).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s after a refused PIN = %d rows, want %d", table, got, want)
		}
	}
	if err := create("Ana Test", "7350"); err != nil {
		t.Fatalf("retry with a free PIN: %v", err)
	}
}
