package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type crudSystemLookupPort struct {
	repo plugincaps.CRUDPort
}

func (p crudSystemLookupPort) GetCompany(ctx context.Context, _, companyID string) (map[string]any, error) {
	return p.repo.Get(ctx, "Company", companyID)
}
func (p crudSystemLookupPort) GetTenant(context.Context, string) (map[string]any, error) {
	return nil, plugincaps.ErrCapabilityUnavailable
}
func (p crudSystemLookupPort) GetTenantByHosts(context.Context, []string) (map[string]any, error) {
	return nil, plugincaps.ErrCapabilityUnavailable
}
func (p crudSystemLookupPort) ListTenants(context.Context, int32, int32) ([]map[string]any, int64, error) {
	return nil, 0, plugincaps.ErrCapabilityUnavailable
}
func (p crudSystemLookupPort) ListCompanies(context.Context, string, int32, int32) ([]map[string]any, int64, error) {
	return nil, 0, plugincaps.ErrCapabilityUnavailable
}

func testSystemLookup(repo plugincaps.CRUDPort) plugincaps.SystemLookupPort {
	return crudSystemLookupPort{repo: repo}
}

func TestValidatePOSTerminalConfigWrite_Success(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "co-1"})
	crudPort := crud.NewCRUDPort(repo)

	repo.Seed("Company", map[string]any{
		"id":        "co-1",
		"tenant_id": "tenant-1",
	})
	repo.Seed("Register", map[string]any{
		"id":         "reg-1",
		"tenant_id":  "tenant-1",
		"company_id": "co-1",
	})

	data := map[string]any{
		"register_id": "reg-1",
		"company_id":  "co-1",
		"tenant_id":   "tenant-1",
		"is_active":   true,
	}

	if err := validatePOSTerminalConfigWrite(ctx, crudPort, testSystemLookup(crudPort), data, ""); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if data["last_used_register_id"] != "reg-1" {
		t.Fatalf("expected last_used_register_id backfill, got %v", data["last_used_register_id"])
	}
}

func TestValidatePOSTerminalConfigWrite_DropsDrawerFields(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "co-1"})
	crudPort := crud.NewCRUDPort(repo)
	repo.Seed("Company", map[string]any{"id": "co-1", "tenant_id": "tenant-1"})
	repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "tenant-1", "company_id": "co-1", "status": "open", "current_balance": 40.0})
	data := map[string]any{
		"register_id": "reg-1", "company_id": "co-1", "tenant_id": "tenant-1",
		"status": "closed", "current_balance": 1.0, "config_name": "Front",
	}
	if err := validatePOSTerminalConfigWrite(ctx, crudPort, testSystemLookup(crudPort), data, ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := data["status"]; ok || data["current_balance"] != nil {
		t.Fatalf("drawer fields kept: %#v", data)
	}
	if data["is_active"] != true || data["config_name"] != "Front" {
		t.Fatalf("config = %#v", data)
	}
	reg, _ := repo.Get(ctx, "Register", "reg-1")
	if reg["status"] != "open" || reg["current_balance"] != 40.0 {
		t.Fatalf("register changed to %#v", reg)
	}
}

func TestValidatePOSTerminalConfigWrite_RegisterCompanyMismatch(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "co-1"})
	crudPort := crud.NewCRUDPort(repo)

	repo.Seed("Company", map[string]any{
		"id":        "co-1",
		"tenant_id": "tenant-1",
	})
	repo.Seed("Register", map[string]any{
		"id":         "reg-1",
		"tenant_id":  "tenant-1",
		"company_id": "co-other",
	})

	data := map[string]any{
		"register_id": "reg-1",
		"company_id":  "co-1",
		"tenant_id":   "tenant-1",
	}

	err := validatePOSTerminalConfigWrite(ctx, crudPort, testSystemLookup(crudPort), data, "")
	if err == nil {
		t.Fatal("expected validation error for register/company mismatch")
	}
}

func TestValidatePOSTerminalConfigWrite_DuplicateRegisterConfig(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "co-1"})
	crudPort := crud.NewCRUDPort(repo)

	repo.Seed("Company", map[string]any{
		"id":        "co-1",
		"tenant_id": "tenant-1",
	})
	repo.Seed("Register", map[string]any{
		"id":         "reg-1",
		"tenant_id":  "tenant-1",
		"company_id": "co-1",
	})
	repo.Seed("POSTerminalConfig", map[string]any{
		"id":          "cfg-existing",
		"register_id": "reg-1",
		"company_id":  "co-1",
		"tenant_id":   "tenant-1",
		"is_active":   true,
	})

	data := map[string]any{
		"register_id": "reg-1",
		"company_id":  "co-1",
		"tenant_id":   "tenant-1",
		"is_active":   true,
	}

	err := validatePOSTerminalConfigWrite(ctx, crudPort, testSystemLookup(crudPort), data, "")
	if err == nil {
		t.Fatal("expected duplicate register validation error")
	}

	inactive := map[string]any{
		"register_id": "reg-1",
		"company_id":  "co-1",
		"tenant_id":   "tenant-1",
		"is_active":   false,
	}
	if err := validatePOSTerminalConfigWrite(ctx, crudPort, testSystemLookup(crudPort), inactive, ""); err != nil {
		t.Fatalf("an inactive config may exist beside the active one: %v", err)
	}
}

func TestValidatePOSTerminalConfigWrite_AllowsUpdateSameRow(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", CompanyID: "co-1"})
	crudPort := crud.NewCRUDPort(repo)

	repo.Seed("Company", map[string]any{
		"id":        "co-1",
		"tenant_id": "tenant-1",
	})
	repo.Seed("Register", map[string]any{
		"id":         "reg-1",
		"tenant_id":  "tenant-1",
		"company_id": "co-1",
	})
	repo.Seed("POSTerminalConfig", map[string]any{
		"id":          "cfg-existing",
		"register_id": "reg-1",
		"company_id":  "co-1",
		"tenant_id":   "tenant-1",
		"is_active":   true,
	})

	data := map[string]any{
		"register_id": "reg-1",
		"company_id":  "co-1",
		"tenant_id":   "tenant-1",
		"config_name": "Updated",
	}

	if err := validatePOSTerminalConfigWrite(ctx, crudPort, testSystemLookup(crudPort), data, "cfg-existing"); err != nil {
		t.Fatalf("expected update of same row to pass, got %v", err)
	}
}
