package users

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A tenant administrator's companies are the stored rows: the system lookup
// has no code, timezone or archived flag, so it showed archived companies as
// live ones and gave every company a code derived from its name and no
// timezone.
func TestGetUserCompanies_TenantAdminGetsStoredCompanies(t *testing.T) {
	companies := []map[string]any{
		{"id": "c-1", "tenant_id": "t1", "name": "Noor Shop", "code": "NOOR", "currency": "EGP", "timezone": "Africa/Cairo", "is_active": true, "archived": false},
		{"id": "c-2", "tenant_id": "t1", "name": "Closed Shop", "currency": "EGP", "is_active": true, "archived": true},
		{"id": "c-3", "tenant_id": "t2", "name": "Other Tenant Shop", "currency": "USD", "is_active": true, "archived": false},
	}
	repo := testutil.NewMockEntityRepository()
	for _, c := range companies {
		repo.Seed("Company", c)
	}
	svc := newTestService(t, Deps{CRUD: crud.NewCRUDPort(repo), System: leanSystemLookup{companies: companies}})

	admin := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c-1", UserID: "admin-1", Role: "tenant_admin"})
	got, err := svc.GetUserCompanies(admin, "admin-1")
	if err != nil {
		t.Fatalf("GetUserCompanies: %v", err)
	}
	if len(got) != 1 || got[0].CompanyID != "c-1" {
		t.Fatalf("companies = %+v, want only the live company of the tenant", got)
	}
	if got[0].Code != "NOOR" || got[0].Timezone != "Africa/Cairo" || got[0].Currency != "EGP" {
		t.Fatalf("company = %+v, want the stored code, timezone and currency", got[0])
	}

	// owner is a tenant administrator like tenant_admin and admin: it holds no
	// company assignment and still works in every company of the tenant.
	owner := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c-1", UserID: "owner-1", Role: "owner"})
	if got, err = svc.GetUserCompanies(owner, "owner-1"); err != nil || len(got) != 1 || got[0].CompanyID != "c-1" {
		t.Fatalf("owner: companies = %+v, %v; want the tenant's live company", got, err)
	}

	// A platform operator outside any tenant still lists through the lookup.
	operator := tenant.WithScope(context.Background(), tenant.Scope{UserID: "op-1", Role: "platform_admin"})
	all, err := svc.GetUserCompanies(operator, "op-1")
	if err != nil || len(all) != len(companies) {
		t.Fatalf("platform operator: %d companies, %v; want %d", len(all), err, len(companies))
	}
}

func TestUserCompanyRecordFromMap_carriesTimezone(t *testing.T) {
	rec := userCompanyRecordFromMap(map[string]any{"id": "c-1", "name": "Company", "timezone": " Africa/Cairo "}, "admin", false)
	if rec.Timezone != "Africa/Cairo" {
		t.Fatalf("company timezone = %q, want Africa/Cairo", rec.Timezone)
	}
}

func TestUserCompanyRecordFromMap_preservesCompanyCurrency(t *testing.T) {
	for _, currency := range []string{"EGP", "USD", "EUR"} {
		rec := userCompanyRecordFromMap(map[string]any{
			"id": "c-1", "name": "Company", "currency": " " + currency + " ",
		}, "admin", false)
		if rec.Currency != currency {
			t.Fatalf("company currency = %q, want %q", rec.Currency, currency)
		}
	}
}

func TestUserCompanyRecordFromMap_defaultsIsActiveTrue(t *testing.T) {
	rec := userCompanyRecordFromMap(map[string]any{
		"id":   "c-1",
		"name": "Noor Shop",
		"code": "NOOR-SHOP",
	}, "admin", false)

	if !rec.IsActive {
		t.Fatal("expected missing is_active to default to active")
	}
	if rec.Archived {
		t.Fatal("expected missing archived to default to false")
	}
	if rec.CompanyID != "c-1" || rec.CompanyName != "Noor Shop" {
		t.Fatalf("unexpected record: %+v", rec)
	}
}

func TestUserCompanyRecordFromMap_respectsExplicitFlags(t *testing.T) {
	rec := userCompanyRecordFromMap(map[string]any{
		"id":        "c-2",
		"name":      "Closed Co",
		"is_active": false,
		"archived":  true,
	}, "viewer", true)

	if rec.IsActive {
		t.Fatal("expected explicit is_active=false")
	}
	if !rec.Archived {
		t.Fatal("expected explicit archived=true")
	}
	if !rec.IsDefault {
		t.Fatal("expected is_default=true")
	}
}

func TestUserCompanyRecordFromMap_carriesListDetails(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	rec := userCompanyRecordFromMap(map[string]any{
		"id": "c-1", "name": "Noor", "legal_name": " Noor LLC ", "city": "Cairo", "country": "Egypt",
		"email": "hi@noor.test", "phone": "0100", "tax_id": "123", "logo_url": "/l.png", "created_at": created,
	}, "admin", false)
	if rec.LegalName != "Noor LLC" || rec.City != "Cairo" || rec.Country != "Egypt" || rec.Email != "hi@noor.test" ||
		rec.Phone != "0100" || rec.TaxID != "123" || rec.LogoURL != "/l.png" {
		t.Fatalf("details not carried: %+v", rec)
	}
	if rec.CreatedAt != "2026-01-02T03:04:05Z" {
		t.Fatalf("created_at = %q", rec.CreatedAt)
	}
	if got := userCompanyRecordFromMap(map[string]any{"id": "c-2", "created_at": "2026-01-01T00:00:00Z"}, "", false).CreatedAt; got != "2026-01-01T00:00:00Z" {
		t.Fatalf("text created_at = %q", got)
	}
}
