//go:build integration

package http_test

import (
	"context"
	"testing"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/auth"
	authcapabilities "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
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

type acceptAllMailer struct{}

func (acceptAllMailer) Available() bool                                    { return true }
func (acceptAllMailer) Send(context.Context, string, string, string) error { return nil }

// TestPublicSignupHTTPFlow signs up a store customer on a tenant host and a
// workspace owner on the apex domain, as the RLS-bound role the server uses.
func TestPublicSignupHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	admin, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, admin)

	suffix := uuid.NewString()[:8]
	customerEmail := "signup-customer-" + suffix + "@example.com"
	ownerEmail := "signup-owner-" + suffix + "@example.com"
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = admin.Exec(bg, `DELETE FROM workspace_members WHERE email IN ($1, $2)`, customerEmail, ownerEmail)
		_, _ = admin.Exec(bg, `DELETE FROM customers WHERE email = $1`, customerEmail)
	})

	pool := testutil.OpenIntegrationRLSDBPool(t, ctx)
	cfg := testutil.Config()
	cfg.AppBaseURL = "https://app.example.com"
	deps := httpTestDepsWith(crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)), pluginkit.ServiceDeps{
		DB: pool, TxMgr: postgres.NewTxManager(pool), Config: cfg,
		EmailSvc: platformemail.NewService(acceptAllMailer{}),
	})
	// The store's customer email check is the customers suite's
	// (customers.signup); without it the store refuses every signup.
	pluginkit.RegisterCapability(deps.Registry, pluginkit.CustomerSignupCapability, accountsport.New(deps.DB))
	userRepo := authrepo.NewUserRepository(pool)
	authSvc := auth.BootstrapService(deps, userRepo)
	svc := systemservice.NewService(deps, authcapabilities.NewAuthServicePort(authSvc.Users, authSvc.Credentials), nil)

	storeHost := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, SignupMode: tenant.SignupModeCustomer})
	customer := systemtypes.PublicRegisterCustomerRequest{
		FullName: "Store Customer", Email: customerEmail, Password: "Customer12345!", CompanyID: companyID,
	}

	noCompany := customer
	noCompany.CompanyID = ""
	if _, err := svc.PublicRegisterCustomer(storeHost, noCompany); err == nil {
		t.Fatal("customer signup without the store's company was accepted")
	}
	otherCompany := customer
	otherCompany.CompanyID = uuid.NewString()
	if _, err := svc.PublicRegisterCustomer(storeHost, otherCompany); err == nil {
		t.Fatal("customer signup for a company outside the host tenant was accepted")
	}

	res, err := svc.PublicRegisterCustomer(storeHost, customer)
	if err != nil {
		t.Fatalf("customer signup: %v", err)
	}
	if res.VerificationRequired {
		t.Fatal("store customers are not asked to verify")
	}
	var role, customerCompany, userTenant string
	var employeeID *string
	if err := admin.QueryRow(ctx, `
SELECT ur.role_type, c.company_id, u.tenant_id::text, u.employee_id
  FROM workspace_members u
  JOIN customers c ON c.id = u.customer_id
  JOIN user_roles ur ON ur.member_id = u.id AND ur.deleted_at IS NULL
 WHERE u.id = $1`, res.UserID).Scan(&role, &customerCompany, &userTenant, &employeeID); err != nil {
		t.Fatalf("customer account not linked to a customer row: %v", err)
	}
	if role != "customer" || customerCompany != companyID || userTenant != tenantID {
		t.Fatalf("role=%s company=%s tenant=%s", role, customerCompany, userTenant)
	}
	if employeeID != nil {
		t.Fatal("a customer login got an employee record")
	}
	if _, err := svc.PublicRegisterCustomer(storeHost, customer); !apperr.IsConflict(err) {
		t.Fatalf("duplicate customer signup: want conflict, got %v", err)
	}
	var customers int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM customers WHERE email = $1`, customerEmail).Scan(&customers); err != nil || customers != 1 {
		t.Fatalf("customer rows = %d (err %v), want 1", customers, err)
	}

	apex := tenant.WithScope(ctx, tenant.Scope{SignupMode: tenant.SignupModeTenantBootstrap})
	owner, err := svc.PublicRegisterCustomer(apex, systemtypes.PublicRegisterCustomerRequest{
		FullName: "Workspace Owner", Email: ownerEmail, Password: "Owner12345678!",
	})
	if err != nil {
		t.Fatalf("workspace owner signup: %v", err)
	}
	if !owner.VerificationRequired {
		t.Fatal("workspace owners must confirm their email")
	}
	var verified *bool
	var ownerRole string
	if err := admin.QueryRow(ctx, `SELECT u.is_verified, ur.role_type FROM workspace_members u JOIN user_roles ur ON ur.member_id = u.id WHERE u.id = $1`, owner.UserID).Scan(&verified, &ownerRole); err != nil {
		t.Fatal(err)
	}
	if verified == nil || *verified || ownerRole != "setup_admin" {
		t.Fatalf("owner is_verified=%v role=%s", verified, ownerRole)
	}
	var tokens int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM auth_tokens WHERE user_id = $1 AND token_type = 'email_verify'`, owner.UserID).Scan(&tokens); err != nil || tokens != 1 {
		t.Fatalf("verification tokens = %d (err %v), want 1", tokens, err)
	}
}
