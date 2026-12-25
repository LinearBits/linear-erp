//go:build integration

package service

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	postgresrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/hr/identity"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/warehouseprov"
	"github.com/LinearBits/linear-erp/internal/modules/pos/registerprov"
	systemrepo "github.com/LinearBits/linear-erp/internal/modules/system/repository"
	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// provisioningDeps wires the service to the test database: entity CRUD and
// transactions on the pool, and the suites' provisioning hooks (the owner's
// employee record, the main warehouse, the first register) as the HR,
// inventory and POS modules register them.
func provisioningDeps(pool *pgxpool.Pool) pluginkit.ServiceDeps {
	deps := depstest.Complete(pluginkit.ServiceDeps{
		CRUD:   crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)),
		Config: testutil.Config(),
		DB:     pool,
		TxMgr:  postgresrepo.NewTxManager(pool),
	})
	deps.Registry.Register(plugincaps.CapHRAccounts, identity.New(pool))
	deps.Registry.Register(plugincaps.CapInventoryProvisioning, warehouseprov.New(pool))
	deps.Registry.Register(plugincaps.CapPOSProvisioning, registerprov.New(pool))
	return deps
}

// signupAccount inserts an account as self-signup leaves it: no tenant, and a
// tenant-less setup_admin role.
func signupAccount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, fullName string) string {
	t.Helper()
	userID := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO workspace_members (id, email, password_hash, full_name) VALUES ($1, $2, 'x', $3)`,
		userID, userID+"@example.test", fullName); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO user_roles (id, member_id, role_type, base_role_type, is_active, is_default, status)
		VALUES ($1, $2, 'setup_admin', 'setup_admin', true, true, 'active')`, uuid.NewString(), userID); err != nil {
		t.Fatalf("insert signup role: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		var tenantID string
		_ = pool.QueryRow(cleanupCtx, `SELECT COALESCE(tenant_id::text, '') FROM workspace_members WHERE id = $1`, userID).Scan(&tenantID)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM user_roles WHERE member_id = $1`, userID)
		_, _ = pool.Exec(cleanupCtx, `UPDATE workspace_members SET employee_id = NULL WHERE id = $1`, userID)
		if tenantID != "" {
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM employees WHERE tenant_id = $1`, tenantID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM registers WHERE tenant_id = $1`, tenantID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM warehouses WHERE tenant_id = $1`, tenantID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM tenant_modules WHERE tenant_id = $1`, tenantID)
		}
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM workspace_members WHERE id = $1`, userID)
		if tenantID != "" {
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM companies WHERE tenant_id = $1`, tenantID)
			_, _ = pool.Exec(cleanupCtx, `DELETE FROM tenants WHERE id = $1`, tenantID)
		}
	})
	return userID
}

func signupScope(ctx context.Context, userID string) context.Context {
	return tenant.WithScope(ctx, tenant.Scope{UserID: userID, Role: "setup_admin"})
}

func TestProvisionTenantCreatesTheSignupAccountsWorkspace(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	repo := systemrepo.NewRepository(pool)
	userID := signupAccount(t, ctx, pool, "Mona Shop Owner")
	host := "shop-" + uuid.NewString()[:8]

	bus := events.NewBus()
	var announced []events.Event
	bus.Subscribe(events.CompanyProvisioned, "test.capture", func(_ context.Context, e events.Event) error {
		announced = append(announced, e)
		return nil
	})
	deps := provisioningDeps(pool)
	deps.EventBus = bus
	deps.Outbox = testutil.BusOutbox{Bus: bus}
	svc := NewService(deps, nil, repo).(*DefaultService)
	req := types.ProvisionTenantRequest{
		StoreName: "Mona's Spices", Host: host, Currency: "EGP", Timezone: "Africa/Cairo",
		Industry: "grocery", Phone: "+201000000000", SalesTaxRate: new(14.0), OwnerPOSPIN: "4821",
	}

	first, err := svc.ProvisionTenant(signupScope(ctx, userID), req)
	if err != nil {
		t.Fatalf("provision: %v", err)
	}
	// The same form sent again finds the workspace instead of making another.
	again, err := svc.ProvisionTenant(signupScope(ctx, userID), req)
	if err != nil {
		t.Fatalf("repeated provision: %v", err)
	}
	if again.TenantID != first.TenantID || again.CompanyID != first.CompanyID || first.Host != host {
		t.Fatalf("repeated provision = %+v, first = %+v", again, first)
	}
	tenantID, companyID := first.TenantID, first.CompanyID

	var tenantName, industry, plan, companyName, currency, timezone string
	if err := pool.QueryRow(ctx, `SELECT t.name, COALESCE(t.industry, ''), COALESCE(t.subscription_plan, ''), c.name, c.currency, COALESCE(c.timezone, '')
		FROM tenants t JOIN companies c ON c.tenant_id = t.id WHERE t.id = $1 AND c.id = $2 AND lower(t.host) = $3`,
		tenantID, companyID, host).Scan(&tenantName, &industry, &plan, &companyName, &currency, &timezone); err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	if tenantName != "Mona's Spices" || companyName != "Mona's Spices" || industry != "grocery" || plan != "trial" ||
		currency != "EGP" || timezone != "Africa/Cairo" {
		t.Fatalf("workspace = %q/%q industry %q plan %q currency %q timezone %q", tenantName, companyName, industry, plan, currency, timezone)
	}

	var userTenant, defaultCompany, linkedEmployee string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(tenant_id::text, ''), COALESCE(default_company_id, ''), COALESCE(employee_id, '') FROM workspace_members WHERE id = $1`,
		userID).Scan(&userTenant, &defaultCompany, &linkedEmployee); err != nil {
		t.Fatalf("load owner: %v", err)
	}
	if userTenant != tenantID || defaultCompany != companyID {
		t.Fatalf("owner tenant = %q company = %q, want the new workspace", userTenant, defaultCompany)
	}

	rows, err := pool.Query(ctx, `SELECT role_type, COALESCE(company_id, '') FROM user_roles
		WHERE member_id = $1 AND deleted_at IS NULL ORDER BY role_type`, userID)
	if err != nil {
		t.Fatalf("load roles: %v", err)
	}
	var roles []string
	for rows.Next() {
		var roleType, roleCompany string
		if err := rows.Scan(&roleType, &roleCompany); err != nil {
			t.Fatalf("scan role: %v", err)
		}
		roles = append(roles, roleType+"@"+roleCompany)
	}
	rows.Close()
	if want := []string{"company_admin@" + companyID, "tenant_admin@"}; !slices.Equal(roles, want) {
		t.Fatalf("owner roles = %v, want %v (the signup role retired)", roles, want)
	}

	var employees int
	var employeeID, posRole, firstName, pinHash string
	if err := pool.QueryRow(ctx, `SELECT COUNT(*), MIN(id), MIN(pos_role), MIN(first_name), COALESCE(MIN(pos_pin_hash), '') FROM employees
		WHERE tenant_id = $1 AND company_id = $2 AND user_id = $3 AND deleted_at IS NULL`,
		tenantID, companyID, userID).Scan(&employees, &employeeID, &posRole, &firstName, &pinHash); err != nil {
		t.Fatalf("count owner employees: %v", err)
	}
	if employees != 1 || linkedEmployee != employeeID || posRole != "tenant_admin" || firstName != "Mona" {
		t.Fatalf("owner employee = %d rows (id %q, user link %q, pos_role %q, first_name %q), want one linked tenant_admin", employees, employeeID, linkedEmployee, posRole, firstName)
	}
	if bcrypt.CompareHashAndPassword([]byte(pinHash), []byte("4821")) != nil {
		t.Fatal("the owner's till PIN was not stored")
	}

	for _, check := range []struct {
		label string
		query string
	}{
		{"warehouse", `SELECT COUNT(*) FROM warehouses WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL`},
		{"register", `SELECT COUNT(*) FROM registers WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL`},
	} {
		var count int
		if err := pool.QueryRow(ctx, check.query, tenantID, companyID).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", check.label, err)
		}
		if count != 1 {
			t.Fatalf("%s count = %d, want 1", check.label, count)
		}
	}

	if len(announced) != 1 {
		t.Fatalf("company.provisioned published %d times, want once", len(announced))
	}
	if e := announced[0]; e.TenantID != tenantID || e.CompanyID != companyID || e.Payload["sales_tax_rate"] != float64(14) ||
		e.Payload["sales_tax_rate_chosen"] != true {
		t.Fatalf("company.provisioned = %+v, want the company and the sales tax rate its owner chose", e)
	}

	// One workspace per account, and one account per host.
	other := req
	other.Host = "other-" + uuid.NewString()[:8]
	if _, err := svc.ProvisionTenant(signupScope(ctx, userID), other); apperr.HTTPStatus(err) != 409 {
		t.Fatalf("a second workspace for the same account: %v, want 409", err)
	}
	rival := signupAccount(t, ctx, pool, "Rival Owner")
	if _, err := svc.ProvisionTenant(signupScope(ctx, rival), req); apperr.HTTPStatus(err) != 409 {
		t.Fatalf("a taken host: %v, want 409", err)
	}
	var rivalTenant string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(tenant_id::text, '') FROM workspace_members WHERE id = $1`, rival).Scan(&rivalTenant); err != nil {
		t.Fatalf("load rival: %v", err)
	}
	if rivalTenant != "" {
		t.Fatalf("the rival joined tenant %q after a refused provisioning", rivalTenant)
	}
}

func TestProvisionTenantSerializesADoubleSubmit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	repo := systemrepo.NewRepository(pool)
	userID := signupAccount(t, ctx, pool, "Double Submit")
	host := "double-" + uuid.NewString()[:8]
	svc := NewService(provisioningDeps(pool), nil, repo).(*DefaultService)
	req := types.ProvisionTenantRequest{StoreName: "Double Submit", Host: host, Currency: "USD", OwnerPOSPIN: "1234"}

	results := make(chan *types.ProvisionTenantResponse, 2)
	errs := make(chan error, 2)
	start := make(chan struct{})
	for range 2 {
		go func() {
			<-start
			res, callErr := svc.ProvisionTenant(signupScope(ctx, userID), req)
			results <- res
			errs <- callErr
		}()
	}
	close(start)
	var tenantIDs []string
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatalf("concurrent provisioning: %v", err)
		}
		tenantIDs = append(tenantIDs, (<-results).TenantID)
	}
	if tenantIDs[0] != tenantIDs[1] {
		t.Fatalf("a double submit created two workspaces: %v", tenantIDs)
	}
	var tenants, registers int
	if err := pool.QueryRow(ctx, `SELECT (SELECT COUNT(*) FROM tenants WHERE lower(host) = $1),
		(SELECT COUNT(*) FROM registers WHERE tenant_id = $2::uuid)`, host, tenantIDs[0]).Scan(&tenants, &registers); err != nil {
		t.Fatalf("count workspace rows: %v", err)
	}
	if tenants != 1 || registers != 1 {
		t.Fatalf("tenants = %d registers = %d, want one of each", tenants, registers)
	}
}
