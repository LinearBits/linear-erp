package service

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestBindDevice_UsesJWTCompanyNotBody(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := tenant.WithScope(adminCtx(), tenant.Scope{
		TenantID:  testTenantID,
		CompanyID: testCompanyID,
		UserID:    "admin",
		Role:      "company_admin",
	})

	resp, err := svc.BindDevice(ctx, testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-1",
		CompanyID:  "attacker-company",
	}, "")
	if err != nil {
		t.Fatalf("bind: %v", err)
	}
	rec, err := svc.store.LoadDevice(ctx, testTenantID, "", resp.DeviceID)
	if err != nil || rec == nil {
		t.Fatalf("load device: %v %v", err, rec)
	}
	if rec.CompanyID != testCompanyID {
		t.Fatalf("stored company = %q, want JWT company %q", rec.CompanyID, testCompanyID)
	}
}

func TestBindDevice_TenantWideRequiresCompanyID(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	_, err := svc.BindDevice(adminCtx(), testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-1",
	}, "")
	if err == nil || !strings.Contains(err.Error(), "company_id is required") {
		t.Fatalf("expected company_id required, got %v", err)
	}
}

func TestBindDevice_RejectsUnknownRegister(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	_, err := svc.BindDevice(adminCtx(), testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-missing",
		CompanyID:  testCompanyID,
	}, "")
	if err == nil || !strings.Contains(err.Error(), "register not found") {
		t.Fatalf("expected register not found, got %v", err)
	}
}

func TestBindDevice_RejectsRegisterFromOtherCompany(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	const otherCo = "pos-sess-co-b"
	seedTestCompany(t, svc.deps.DB, testTenantID, otherCo, "Other company")
	seedTestRegisters(t, svc.deps.DB, testTenantID, otherCo, "reg-other-co")

	_, err := svc.BindDevice(adminCtx(), testTenantID, "admin-1", BindDeviceRequest{
		RegisterID: "reg-other-co",
		CompanyID:  testCompanyID,
	}, "")
	if err == nil || !strings.Contains(err.Error(), "register not found") {
		t.Fatalf("expected register not found for cross-company bind, got %v", err)
	}
}

func TestGenerateDeviceLink_UsesJWTCompanyNotBody(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	ctx := tenant.WithScope(adminCtx(), tenant.Scope{
		TenantID:  testTenantID,
		CompanyID: testCompanyID,
		UserID:    "admin",
		Role:      "company_admin",
	})
	gen, err := svc.GenerateDeviceLink(ctx, testTenantID, DeviceLinkGenerateRequest{
		RegisterID: "reg-1",
		CompanyID:  "attacker-company",
		Method:     DeviceLinkMethodQR,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	claim, err := svc.ClaimDeviceLink(ctx, DeviceLinkClaimRequest{PairingToken: gen.PairingToken}, "127.0.0.1")
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if claim.CompanyID != testCompanyID {
		t.Fatalf("claimed company = %q, want JWT company %q", claim.CompanyID, testCompanyID)
	}
}

func TestGenerateDeviceLink_RejectsUnknownRegister(t *testing.T) {
	svc, mr := newServiceForTest(t)
	defer mr.Close()
	_, err := svc.GenerateDeviceLink(adminCtx(), testTenantID, DeviceLinkGenerateRequest{
		RegisterID: "reg-missing",
		CompanyID:  testCompanyID,
		Method:     DeviceLinkMethodQR,
	})
	if err == nil || !strings.Contains(err.Error(), "register not found") {
		t.Fatalf("expected register not found, got %v", err)
	}
}
