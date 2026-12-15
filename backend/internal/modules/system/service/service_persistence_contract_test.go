package service

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/system/repository"
	"github.com/LinearBits/linear-erp/internal/modules/system/repository/repomock"
	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type provisioningTxContextKey struct{}

type recordingTxManager struct {
	called bool
}

func (m *recordingTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	m.called = true
	return fn(context.WithValue(ctx, provisioningTxContextKey{}, true), nil)
}

func (m *recordingTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.WithTx(ctx, fn)
}

type provisioningSystemRepo struct {
	repomock.NoOp
	calls        []string
	allCallsInTx bool
	// existing is the workspace the caller already belongs to.
	existing  repository.OwnerWorkspace
	created   repository.NewWorkspace
	createErr error
	// registerWarehouse is the warehouse the register was provisioned in;
	// linkedEmployee the employee record linked to the owner.
	registerWarehouse string
	linkedEmployee    string
}

func (r *provisioningSystemRepo) record(ctx context.Context, name string) {
	r.calls = append(r.calls, name)
	if inTx, _ := ctx.Value(provisioningTxContextKey{}).(bool); !inTx {
		r.allCallsInTx = false
	}
}

func (r *provisioningSystemRepo) LockProvisioningOwner(ctx context.Context, _ string) error {
	r.record(ctx, "lock_owner")
	return nil
}

func (r *provisioningSystemRepo) FindOwnerWorkspace(ctx context.Context, _ string) (repository.OwnerWorkspace, error) {
	r.record(ctx, "find_owner_workspace")
	return r.existing, nil
}

func (r *provisioningSystemRepo) CreateWorkspace(ctx context.Context, w repository.NewWorkspace) error {
	r.record(ctx, "create_workspace")
	r.created = w
	return r.createErr
}

func (r *provisioningSystemRepo) AttachOwnerToTenant(ctx context.Context, _, _, _ string) error {
	r.record(ctx, "attach_owner")
	return nil
}

func (r *provisioningSystemRepo) LinkWorkspaceOwnerProfile(ctx context.Context, _, _ string) error {
	r.record(ctx, "link_owner_profile")
	return nil
}

func (r *provisioningSystemRepo) EnsureTenantAdminRoleTenantScope(ctx context.Context, _, _ string, _ time.Time) error {
	r.record(ctx, "tenant_role")
	return nil
}

func (r *provisioningSystemRepo) EnsureCompanyAdminRoleCompanyScope(ctx context.Context, _, _, _ string, _ time.Time) error {
	r.record(ctx, "company_role")
	return nil
}

func (r *provisioningSystemRepo) LoadOwnerAccount(ctx context.Context, _ string) (repository.OwnerAccount, error) {
	r.record(ctx, "load_owner_account")
	return repository.OwnerAccount{Email: "owner@example.test", FullName: "Owner Person"}, nil
}

func (r *provisioningSystemRepo) LinkOwnerEmployee(ctx context.Context, _, employeeID string) error {
	r.record(ctx, "link_owner_employee")
	r.linkedEmployee = employeeID
	return nil
}

type provisioningPorts struct {
	repo *provisioningSystemRepo
}

func (p provisioningPorts) CreateDefaultWarehouse(ctx context.Context, _ plugincaps.CompanyDefaults) (string, error) {
	p.repo.record(ctx, "create_warehouse")
	return "warehouse-1", nil
}

func (p provisioningPorts) CreateDefaultRegister(ctx context.Context, _ plugincaps.CompanyDefaults, warehouseID string) error {
	p.repo.record(ctx, "create_register")
	p.repo.registerWarehouse = warehouseID
	return nil
}

func (p provisioningPorts) CreateDefaultChart(ctx context.Context, company plugincaps.CompanyDefaults) error {
	p.repo.record(ctx, "create_chart")
	if scope := tenant.FromContext(ctx); scope.TenantID != company.TenantID || scope.CompanyID != company.CompanyID {
		return errors.New("chart setup did not use the new company's context")
	}
	return nil
}

func (p provisioningPorts) CreateDefaultTaxZone(ctx context.Context, _ plugincaps.CompanyDefaults, salesTax plugincaps.SalesTaxDefaults) error {
	p.repo.record(ctx, "create_tax_zone")
	if salesTax.Rate != 14 || salesTax.Name != "VAT" || !salesTax.Chosen {
		return errors.New("tax setup did not use the signup tax rate")
	}
	return nil
}

func (p provisioningPorts) EnsureOwnerEmployee(ctx context.Context, owner plugincaps.OwnerEmployee) (string, bool, error) {
	p.repo.record(ctx, "ensure_owner_employee")
	if owner.Email != "owner@example.test" || owner.PINHash == "" {
		return "", false, errors.New("owner employee without the account's email or PIN hash")
	}
	return "employee-1", true, nil
}

func (provisioningPorts) EmployeeIdentities(context.Context, plugincaps.EmployeeIdentityQuery) ([]plugincaps.EmployeeIdentity, error) {
	return nil, nil
}

func (provisioningPorts) ClearAccountCredentials(context.Context, string, string, string) error {
	return nil
}

func (provisioningPorts) ActiveEmployeeCounts(context.Context) (map[string]int64, error) {
	return nil, nil
}

func (r *provisioningSystemRepo) SeedCoreTenantModules(ctx context.Context, _, _ string) error {
	r.record(ctx, "seed_core_modules")
	return nil
}

func (r *provisioningSystemRepo) SeedCompanyModules(ctx context.Context, _, _, _ string) error {
	r.record(ctx, "seed_company_modules")
	return nil
}

func (r *provisioningSystemRepo) ApplyPlanModules(ctx context.Context, _, _, _ string) error {
	r.record(ctx, "apply_plan_modules")
	return nil
}

func provisioningService(repo *provisioningSystemRepo) (*DefaultService, *recordingTxManager) {
	svc, txMgr := provisioningServiceWithout(repo)
	ports := provisioningPorts{repo: repo}
	svc.registry.Register(plugincaps.CapHRAccounts, ports)
	svc.registry.Register(plugincaps.CapInventoryProvisioning, ports)
	svc.registry.Register(plugincaps.CapPOSProvisioning, ports)
	svc.registry.Register(plugincaps.CapFinanceProvisioning, ports)
	svc.registry.Register(plugincaps.CapTaxProvisioning, ports)
	return svc, txMgr
}

// provisioningServiceWithout is a system service in a build or a tenant
// without the people, supply and commerce suites: no provisioning ports.
func provisioningServiceWithout(repo *provisioningSystemRepo) (*DefaultService, *recordingTxManager) {
	txMgr := &recordingTxManager{}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{Config: testutil.Config()}), nil, repo).(*DefaultService)
	svc.txMgr = txMgr
	return svc, txMgr
}

func signupOwnerContext() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{UserID: "signup-user", Role: "setup_admin"})
}

func shopRequest() types.ProvisionTenantRequest {
	return types.ProvisionTenantRequest{
		StoreName: " Spice House ", Host: "SpiceHouse", Currency: "egp",
		Timezone: "Africa/Cairo", Industry: "Retail", SalesTaxRate: new(14.0), OwnerPOSPIN: "4821",
	}
}

func TestProvisionTenantCreatesTheWorkspaceInOneTransaction(t *testing.T) {
	repo := &provisioningSystemRepo{allCallsInTx: true}
	svc, txMgr := provisioningService(repo)

	res, err := svc.ProvisionTenant(signupOwnerContext(), shopRequest())
	if err != nil {
		t.Fatalf("ProvisionTenant: %v", err)
	}
	if !txMgr.called || !repo.allCallsInTx {
		t.Fatalf("transaction called=%v all repository calls in transaction=%v", txMgr.called, repo.allCallsInTx)
	}
	want := []string{
		"lock_owner", "find_owner_workspace", "create_workspace",
		"attach_owner", "tenant_role", "company_role", "link_owner_profile",
		"load_owner_account", "ensure_owner_employee", "link_owner_employee",
		"create_warehouse", "create_register", "create_chart", "create_tax_zone",
		"apply_plan_modules", "seed_core_modules", "seed_company_modules",
	}
	if !slices.Equal(repo.calls, want) {
		t.Fatalf("calls = %v, want %v", repo.calls, want)
	}
	if repo.registerWarehouse != "warehouse-1" || repo.linkedEmployee != "employee-1" {
		t.Fatalf("register warehouse = %q, linked employee = %q; want the provisioned ones", repo.registerWarehouse, repo.linkedEmployee)
	}
	w := repo.created
	if w.Name != "Spice House" || w.Host != "spicehouse" || w.Currency != "EGP" ||
		w.Timezone != "Africa/Cairo" || w.Industry != "retail" || w.CreatedBy != "signup-user" {
		t.Fatalf("workspace = %+v", w)
	}
	if !res.Success || res.TenantID != w.TenantID || res.CompanyID != w.CompanyID || res.Host != "spicehouse" {
		t.Fatalf("response = %+v, workspace = %+v", res, w)
	}
}

// A build or a tenant without HR, inventory and POS still provisions the
// workspace: it just gets no owner employee record, warehouse or register.
func TestProvisionTenantWithoutDomainSuites(t *testing.T) {
	repo := &provisioningSystemRepo{allCallsInTx: true}
	svc, _ := provisioningServiceWithout(repo)

	res, err := svc.ProvisionTenant(signupOwnerContext(), shopRequest())
	if err != nil || res == nil || !res.Success {
		t.Fatalf("ProvisionTenant = %+v, %v", res, err)
	}
	want := []string{
		"lock_owner", "find_owner_workspace", "create_workspace",
		"attach_owner", "tenant_role", "company_role", "link_owner_profile",
		"apply_plan_modules", "seed_core_modules", "seed_company_modules",
	}
	if !slices.Equal(repo.calls, want) || !repo.allCallsInTx {
		t.Fatalf("calls = %v (all in tx %v), want %v", repo.calls, repo.allCallsInTx, want)
	}
}

// Without inventory the first register has no warehouse.
func TestProvisionTenantRegisterWithoutInventory(t *testing.T) {
	repo := &provisioningSystemRepo{allCallsInTx: true}
	svc, _ := provisioningServiceWithout(repo)
	svc.registry.Register(plugincaps.CapPOSProvisioning, provisioningPorts{repo: repo})

	if _, err := svc.ProvisionTenant(signupOwnerContext(), shopRequest()); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(repo.calls, "create_warehouse") || !slices.Contains(repo.calls, "create_register") || repo.registerWarehouse != "" {
		t.Fatalf("calls = %v, register warehouse %q; want a register without a warehouse", repo.calls, repo.registerWarehouse)
	}
}

func TestProvisionTenantReturnsTheWorkspaceOfARepeatedSubmit(t *testing.T) {
	repo := &provisioningSystemRepo{
		existing: repository.OwnerWorkspace{TenantID: "tenant-1", CompanyID: "company-1", Host: "spicehouse"},
	}
	svc, _ := provisioningService(repo)

	res, err := svc.ProvisionTenant(signupOwnerContext(), shopRequest())
	if err != nil {
		t.Fatalf("ProvisionTenant: %v", err)
	}
	if res.TenantID != "tenant-1" || res.CompanyID != "company-1" {
		t.Fatalf("response = %+v, want the existing workspace", res)
	}
	if slices.Contains(repo.calls, "create_workspace") {
		t.Fatalf("a repeated submit created a second workspace: %v", repo.calls)
	}
}

func TestProvisionTenantRefusesASecondWorkspace(t *testing.T) {
	repo := &provisioningSystemRepo{
		existing: repository.OwnerWorkspace{TenantID: "tenant-1", CompanyID: "company-1", Host: "othershop"},
	}
	svc, _ := provisioningService(repo)

	if _, err := svc.ProvisionTenant(signupOwnerContext(), shopRequest()); apperr.HTTPStatus(err) != 409 {
		t.Fatalf("expected 409 for an account that already has a workspace, got %v", err)
	}
	if slices.Contains(repo.calls, "create_workspace") {
		t.Fatalf("a second workspace was created: %v", repo.calls)
	}
}

func TestProvisionTenantReportsATakenHost(t *testing.T) {
	repo := &provisioningSystemRepo{createErr: repository.ErrHostTaken}
	svc, _ := provisioningService(repo)

	if _, err := svc.ProvisionTenant(signupOwnerContext(), shopRequest()); apperr.HTTPStatus(err) != 409 {
		t.Fatalf("expected 409 for a taken host, got %v", err)
	}
	if slices.Contains(repo.calls, "attach_owner") {
		t.Fatalf("owner attached to a workspace that was not created: %v", repo.calls)
	}
}

func TestProvisionTenantPropagatesACreateFailure(t *testing.T) {
	repo := &provisioningSystemRepo{createErr: errors.New("database unavailable")}
	svc, _ := provisioningService(repo)

	if _, err := svc.ProvisionTenant(signupOwnerContext(), shopRequest()); err == nil {
		t.Fatal("expected the create failure")
	}
	if slices.Contains(repo.calls, "create_warehouse") {
		t.Fatalf("provisioning continued after a failed create: %v", repo.calls)
	}
}

func TestProvisionTenantDoesNotBindPlatformOperatorToWorkspace(t *testing.T) {
	repo := &provisioningSystemRepo{}
	svc, _ := provisioningService(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "platform-operator", Role: "platform_admin"})

	res, err := svc.ProvisionTenant(ctx, shopRequest())
	if err != nil || res == nil || !res.Success {
		t.Fatalf("platform provisioning response=%+v err=%v", res, err)
	}
	for _, call := range repo.calls {
		switch call {
		case "lock_owner", "attach_owner", "tenant_role", "company_role", "ensure_owner_employee":
			t.Fatalf("platform operator became workspace owner: %v", repo.calls)
		}
	}
	if !slices.Contains(repo.calls, "create_register") {
		t.Fatalf("workspace not provisioned: %v", repo.calls)
	}
}

func TestProvisionTenantValidatesTheFormBeforeWriting(t *testing.T) {
	cases := map[string]func(*types.ProvisionTenantRequest){
		"store name too short": func(r *types.ProvisionTenantRequest) { r.StoreName = "S" },
		"host too short":       func(r *types.ProvisionTenantRequest) { r.Host = "sp" },
		"host with a space":    func(r *types.ProvisionTenantRequest) { r.Host = "spice house" },
		"reserved host":        func(r *types.ProvisionTenantRequest) { r.Host = "admin" },
		"currency not a code":  func(r *types.ProvisionTenantRequest) { r.Currency = "pounds" },
		"unknown time zone":    func(r *types.ProvisionTenantRequest) { r.Timezone = "Mars/Olympus" },
		"sales tax of 100":     func(r *types.ProvisionTenantRequest) { r.SalesTaxRate = new(100.0) },
		"negative sales tax":   func(r *types.ProvisionTenantRequest) { r.SalesTaxRate = new(-1.0) },
		"PIN with a letter":    func(r *types.ProvisionTenantRequest) { r.OwnerPOSPIN = "12a4" },
		"PIN too short":        func(r *types.ProvisionTenantRequest) { r.OwnerPOSPIN = "123" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			repo := &provisioningSystemRepo{}
			svc, txMgr := provisioningService(repo)
			req := shopRequest()
			mutate(&req)
			if _, err := svc.ProvisionTenant(signupOwnerContext(), req); apperr.HTTPStatus(err) != 422 {
				t.Fatalf("expected 422, got %v", err)
			}
			if txMgr.called || len(repo.calls) != 0 {
				t.Fatalf("an invalid form reached the database: %v", repo.calls)
			}
		})
	}
}
