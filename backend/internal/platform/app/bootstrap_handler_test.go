package app

import (
	"context"
	"strings"
	"testing"

	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type bootstrapCurrencyAuth struct{}

func (bootstrapCurrencyAuth) GetUserCompanies(context.Context, string) ([]authtypes.UserCompanyRecord, error) {
	return []authtypes.UserCompanyRecord{
		{CompanyID: "c-eg", CompanyName: "Cairo", Currency: "EGP", Timezone: "Africa/Cairo", IsActive: true},
		{CompanyID: "c-us", CompanyName: "New York", Currency: "USD", IsActive: true},
	}, nil
}

func TestBootstrapCompanies_preservesCurrencyForEachWorkspace(t *testing.T) {
	h := bootstrapHandler{auth: bootstrapCurrencyAuth{}}
	companies, err := h.loadCompanies(context.Background(), "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(companies) != 2 || companies[0]["currency"] != "EGP" || companies[1]["currency"] != "USD" {
		t.Fatalf("unexpected company currencies: %+v", companies)
	}
	// Every "company day" screen reads the timezone from this context.
	if companies[0]["timezone"] != "Africa/Cairo" {
		t.Fatalf("company timezone = %v, want Africa/Cairo", companies[0]["timezone"])
	}
}

func TestBootstrapRoleSubjectIDs_dedupesUserAndEmployee(t *testing.T) {
	ids := bootstrapRoleSubjectIDs(tenant.Scope{
		UserID:     "u1",
		EmployeeID: "e1",
	})
	if len(ids) != 2 || ids[0] != "u1" || ids[1] != "e1" {
		t.Fatalf("ids=%v", ids)
	}
}

func TestBootstrapCompanyID_namesTheCompanyTheSessionWorksIn(t *testing.T) {
	if got := bootstrapCompanyID(tenant.Scope{TenantID: "t1", CompanyID: " c-landed "}); got != "c-landed" {
		t.Fatalf("companyId = %q, want the scope's company", got)
	}
	if got := bootstrapCompanyID(tenant.Scope{TenantID: "t1"}); got != "" {
		t.Fatalf("companyId = %q, want none for a session in no company", got)
	}
}

func TestBootstrapRoleSubjectIDs_skipsDuplicates(t *testing.T) {
	ids := bootstrapRoleSubjectIDs(tenant.Scope{UserID: "u1", EmployeeID: "u1"})
	if len(ids) != 1 || ids[0] != "u1" {
		t.Fatalf("ids=%v", ids)
	}
}

func TestMergeCompanyEnablementOverrides_inheritsTenantWhenNoCompanyRow(t *testing.T) {
	tenantEnabled := map[string]bool{"crm": true, "manufacturing": false}
	if got := mergeCompanyEnablementOverrides(tenantEnabled, nil); got["crm"] != true {
		t.Fatalf("nil company overrides must keep tenant crm: %+v", got)
	}
	merged := mergeCompanyEnablementOverrides(tenantEnabled, map[string]bool{"crm": false, "payroll": true})
	if merged["crm"] != false || merged["manufacturing"] != false || merged["payroll"] != true {
		t.Fatalf("company rows must overlay tenant map: %+v", merged)
	}
}

func TestHasPlatformAdminUserRole(t *testing.T) {
	if hasPlatformAdminUserRole([]map[string]any{{"role_type": "tenant_admin"}}) {
		t.Fatal("tenant_admin should not count as platform admin row")
	}
	if !hasPlatformAdminUserRole([]map[string]any{{"role_type": "platform_admin"}}) {
		t.Fatal("expected platform_admin row")
	}
}

func TestLoadActiveModulesSQL_OmitsHeavyColumns(t *testing.T) {
	q := loadActiveModulesSQL()
	if !strings.Contains(q, "json_build_object") {
		t.Fatal("expected a shell-column projection")
	}
	for _, heavy := range []string{"pages", "raw_payload", "row_to_json"} {
		if strings.Contains(q, heavy) {
			t.Fatalf("bootstrap modules SQL must omit %s: %s", heavy, q)
		}
	}
}

func TestBootstrapAuthMode_reportsWhoManagesSignIn(t *testing.T) {
	if got := (&bootstrapHandler{}).authMode(); got != authModeERP {
		t.Fatalf("standalone authMode = %q, want %q", got, authModeERP)
	}
	h := newBootstrapHandler(nil, nil, nil, nil).withLinearBitsSignIn(true)
	if got := h.authMode(); got != authModeLinearBits {
		t.Fatalf("embedded authMode = %q, want %q", got, authModeLinearBits)
	}
}
