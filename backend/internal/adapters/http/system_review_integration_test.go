//go:build integration

package http_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/auth"
	authcapabilities "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/customers/accountsport"
	systemservice "github.com/LinearBits/linear-erp/internal/modules/system/service"
	systemtypes "github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// TestStoreSignupRefusedWhileTheWorkspaceIsSuspended signs up a customer on
// the host of a suspended workspace: no account is made (its users could not
// sign in), and the same signup goes through once the workspace is active.
func TestStoreSignupRefusedWhileTheWorkspaceIsSuspended(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	admin, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	email := "suspended-signup-" + uuid.NewString()[:8] + "@example.com"
	if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name, is_active) VALUES ($1, 'Suspended Store', false)`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Suspended Shop', 'EGP')`, companyID, tenantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = admin.Exec(bg, `DELETE FROM user_roles WHERE member_id IN (SELECT id FROM workspace_members WHERE email = $1)`, email)
		_, _ = admin.Exec(bg, `DELETE FROM workspace_members WHERE email = $1`, email)
		_, _ = admin.Exec(bg, `DELETE FROM customers WHERE email = $1`, email)
		_, _ = admin.Exec(bg, `DELETE FROM document_sequences WHERE tenant_id = $1`, tenantID)
		_, _ = admin.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = admin.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	deps := httpTestDepsWith(crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)), pluginkit.ServiceDeps{
		DB: pool, TxMgr: postgres.NewTxManager(pool), Config: testutil.Config(),
		EmailSvc: platformemail.NewService(acceptAllMailer{}),
	})
	pluginkit.RegisterCapability(deps.Registry, pluginkit.CustomerSignupCapability, accountsport.New(deps.DB))
	authSvc := auth.BootstrapService(deps, authrepo.NewUserRepository(pool))
	svc := systemservice.NewService(deps, authcapabilities.NewAuthServicePort(authSvc.Users, authSvc.Credentials), nil)

	storeHost := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, SignupMode: tenant.SignupModeCustomer})
	req := systemtypes.PublicRegisterCustomerRequest{
		FullName: "Store Customer", Email: email, Password: "Customer12345!", CompanyID: companyID,
	}
	if _, err := svc.PublicRegisterCustomer(storeHost, req); apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("signup on a suspended workspace: want a validation error, got %v", err)
	}
	var users int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM workspace_members WHERE email = $1`, email).Scan(&users); err != nil || users != 0 {
		t.Fatalf("accounts made on a suspended workspace = %d (err %v)", users, err)
	}

	if _, err := admin.Exec(ctx, `UPDATE tenants SET is_active = true WHERE id = $1`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PublicRegisterCustomer(storeHost, req); err != nil {
		t.Fatalf("signup once the workspace is active again: %v", err)
	}
}
