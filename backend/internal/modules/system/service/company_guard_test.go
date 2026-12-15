package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestCompanySaveKeepsProfileAndSettings(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	companies := newCompanyService(deps, nil)
	ctx := context.Background()

	if _, err := companies.Create(ctx, map[string]any{"name": "Acme", "currency": "USD", "is_system": true}); err == nil {
		t.Fatal("a company must not be marked system")
	}
	if _, err := companies.Create(ctx, map[string]any{"name": "Acme", "currency": "USD", "status": "active"}); err == nil {
		t.Fatal("a status must be refused")
	}
	created, err := companies.Create(ctx, map[string]any{"name": "  Acme  ", "currency": "usd"})
	if err != nil {
		t.Fatalf("create company: %v", err)
	}
	if created["name"] != "Acme" || created["currency"] != "USD" || created["is_active"] != true {
		t.Fatalf("company = %#v", created)
	}
	id := convID(created["id"])
	updated, err := companies.Update(ctx, id, map[string]any{
		"settings":             map[string]any{"enabled_payment_methods": []any{"cash"}},
		"currency":             "egp",
		"fiscal_year_start":    7,
		"prices_include_tax":   true,
		"fx_rate_max_age_days": 31,
	})
	if err != nil {
		t.Fatalf("save settings: %v", err)
	}
	if updated["currency"] != "EGP" || updated["prices_include_tax"] != true || updated["fiscal_year_start"] != 7 {
		t.Fatalf("updated = %#v", updated)
	}
	if _, err := companies.Update(ctx, id, map[string]any{"tenant_id": "other"}); err == nil {
		t.Fatal("a company must not move to another tenant")
	}
	if _, err := companies.Update(ctx, id, map[string]any{"fiscal_year_start": 13}); err == nil {
		t.Fatal("a fiscal year start outside 1-12 must be refused")
	}
}

// Signup provisions a company without a fiscal year start. A client that
// reads such a company and saves it back sends the null with the record.
func TestCompanyUpdateAcceptsTheStoredRecord(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{
		"id": "c1", "name": "Acme", "currency": "EGP", "is_active": true,
		"fiscal_year_start": nil, "fx_rate_max_age_days": 31, "prices_include_tax": false, "settings": map[string]any{},
	})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	companies := newCompanyService(deps, nil)

	record := map[string]any{
		"id": "c1", "name": "Acme Trading", "currency": "EGP", "is_active": true,
		"fiscal_year_start": nil, "fx_rate_max_age_days": 31, "prices_include_tax": false, "settings": map[string]any{},
	}
	updated, err := companies.Update(context.Background(), "c1", record)
	if err != nil {
		t.Fatalf("saving the stored record with a new name: %v", err)
	}
	if updated["name"] != "Acme Trading" || updated["fiscal_year_start"] != nil {
		t.Fatalf("updated = %#v", updated)
	}
}

func TestCompanyEmailMustBeAnAddress(t *testing.T) {
	data := map[string]any{"email": "not-an-email"}
	if err := normalizeCompanyEmail(data); err == nil {
		t.Fatal("an invalid company email must be refused")
	}
	data = map[string]any{"email": "  Owner@Shop.Example "}
	if err := normalizeCompanyEmail(data); err != nil || data["email"] != "owner@shop.example" {
		t.Fatalf("email = %#v, err = %v", data["email"], err)
	}
	data = map[string]any{"email": "  "}
	if err := normalizeCompanyEmail(data); err != nil || data["email"] != nil {
		t.Fatalf("blank email = %#v, err = %v", data["email"], err)
	}
}

func TestCompanyNameHasAMaximumLength(t *testing.T) {
	if err := normalizeCompanyName(map[string]any{"name": strings.Repeat("N", 201)}, false); err == nil {
		t.Fatal("a 201-character company name must be refused")
	}
	if err := normalizeCompanyName(map[string]any{"name": strings.Repeat("ن", 200)}, false); err != nil {
		t.Fatalf("a 200-character name: %v", err)
	}
}

func TestCompanyTaxIDIsTrimmedAndBounded(t *testing.T) {
	data := map[string]any{"tax_id": " 123-456-789 "}
	if err := normalizeCompanyTaxID(data); err != nil || data["tax_id"] != "123-456-789" {
		t.Fatalf("tax_id = %#v, err = %v", data["tax_id"], err)
	}
	if err := normalizeCompanyTaxID(map[string]any{"tax_id": strings.Repeat("9", 51)}); err == nil {
		t.Fatal("a 51-character tax id must be refused")
	}
}

// A company save with finance settings the readers cannot use is refused.
func TestCompanyFinanceSettingsAreValidatedOnSave(t *testing.T) {
	bad := map[string]any{"settings": map[string]any{"aging_buckets": []any{60.0, 30.0}}}
	if err := normalizeCompanySettings(bad); err == nil {
		t.Fatal("descending aging limits must be refused")
	}
	if err := normalizeCompanySettings(map[string]any{"settings": map[string]any{"default_bill_terms": "net_45"}}); err == nil {
		t.Fatal("unknown bill terms must be refused")
	}
	good := map[string]any{"settings": map[string]any{"document_currencies": []any{"usd"}, "budget_enforcement": "warn"}}
	if err := normalizeCompanySettings(good); err != nil {
		t.Fatal(err)
	}
	if got := good["settings"].(map[string]any)["document_currencies"].([]string); len(got) != 1 || got[0] != "USD" {
		t.Fatalf("currencies = %v", got)
	}
}

func TestCompanyCurrencyIsFixedOncePosted(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "name": "Acme", "currency": "EGP", "is_active": true})
	repo.Seed("Company", map[string]any{"id": "c2", "name": "Beta", "currency": "EGP", "is_active": true})
	repo.Seed("JournalEntry", map[string]any{"id": "j1", "company_id": "c1", "entry_number": "JRN-1"})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	companies := newCompanyService(deps, nil)
	ctx := context.Background()

	if _, err := companies.Update(ctx, "c1", map[string]any{"currency": "USD"}); err == nil {
		t.Fatal("the currency of a company with journal entries was changed")
	}
	// Sending the stored currency back is not a change.
	if _, err := companies.Update(ctx, "c1", map[string]any{"currency": "egp", "name": "Acme Trading"}); err != nil {
		t.Fatalf("saving the stored currency: %v", err)
	}
	// A company that posted nothing can still switch.
	if _, err := companies.Update(ctx, "c2", map[string]any{"currency": "USD"}); err != nil {
		t.Fatalf("changing an unused company's currency: %v", err)
	}
}

func TestCompanyTimezoneMustLoad(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	companies := newCompanyService(deps, nil)
	ctx := context.Background()

	for _, bad := range []any{"Cairo", "", "Local", "Africa/Nowhere"} {
		if _, err := companies.Create(ctx, map[string]any{"name": "Acme", "currency": "EGP", "timezone": bad}); err == nil {
			t.Fatalf("time zone %q was accepted", bad)
		}
	}
	created, err := companies.Create(ctx, map[string]any{"name": "Acme", "currency": "EGP", "timezone": " Africa/Cairo "})
	if err != nil {
		t.Fatalf("create with a real time zone: %v", err)
	}
	if created["timezone"] != "Africa/Cairo" {
		t.Fatalf("timezone = %v", created["timezone"])
	}
}

func TestCompanyLogoMustBeAnImageReference(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	companies := newCompanyService(deps, nil)
	ctx := context.Background()

	for _, bad := range []string{"javascript:alert(1)", "data:image/svg+xml;base64,AAAA", "//evil.test/x.png", "http://a b", `/\evil.test/x.png`} {
		if _, err := companies.Create(ctx, map[string]any{"name": "Acme", "currency": "EGP", "logo_url": bad}); err == nil {
			t.Fatalf("logo %q was accepted", bad)
		}
	}
	for _, good := range []string{"https://cdn.test/logo.png", "/api/v1/files/abc", "default:logo/circle-coral", ""} {
		if _, err := companies.Create(ctx, map[string]any{"name": "Acme", "currency": "EGP", "logo_url": good}); err != nil {
			t.Fatalf("logo %q was refused: %v", good, err)
		}
	}
}

// Company rows are pinned to the tenant only: the admin of one company must
// not rename or delete another company of the same workspace, while the owner
// may change any of them.
func TestCompanyWritesStayInTheCallersCompany(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	for _, id := range []string{"c1", "c2"} {
		repo.Seed("Company", map[string]any{"id": id, "tenant_id": "t1", "name": "Co " + id, "currency": "EGP", "is_active": true, "archived": false})
	}
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	companies := newCompanyService(deps, nil)
	as := func(role string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: role})
	}

	if _, err := companies.Update(as("company_admin"), "c2", map[string]any{"name": "Taken"}); !apperr.IsForbidden(err) {
		t.Fatalf("company admin renaming a sibling company: %v", err)
	}
	if err := companies.Delete(as("company_admin"), "c2"); !apperr.IsForbidden(err) {
		t.Fatalf("company admin deleting a sibling company: %v", err)
	}
	if _, err := companies.Update(as("company_admin"), "c1", map[string]any{"name": "Own"}); err != nil {
		t.Fatalf("company admin renaming their own company: %v", err)
	}
	if _, err := companies.Update(as("tenant_admin"), "c2", map[string]any{"name": "Renamed"}); err != nil {
		t.Fatalf("workspace owner renaming a company: %v", err)
	}
	if _, err := companies.Archive(as("company_admin"), "c2"); !apperr.IsForbidden(err) {
		t.Fatalf("company admin archiving a sibling company: %v", err)
	}
	if _, err := companies.Restore(as("company_admin"), "c2"); !apperr.IsForbidden(err) {
		t.Fatalf("company admin restoring a sibling company: %v", err)
	}
	if _, err := companies.Archive(as("tenant_admin"), "c2"); err != nil {
		t.Fatalf("workspace owner archiving a company: %v", err)
	}
	// Closing a company is the owner's, even the one the admin works in.
	if _, err := companies.Update(as("company_admin"), "c1", map[string]any{"is_active": false}); !apperr.IsForbidden(err) {
		t.Fatalf("company admin switching off their own company: %v", err)
	}
	if _, err := companies.Archive(as("company_admin"), "c1"); !apperr.IsForbidden(err) {
		t.Fatalf("company admin archiving their own company: %v", err)
	}
	if err := companies.Delete(as("company_admin"), "c1"); !apperr.IsForbidden(err) {
		t.Fatalf("company admin deleting their own company: %v", err)
	}
}

// Only the workspace owner adds companies: company_admin holds every action
// on its own company and would otherwise create (and administer) siblings.
func TestCompanyCreateIsForTenantAdmins(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	companies := newCompanyService(deps, nil)
	as := func(role string) context.Context {
		return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: role})
	}
	for _, role := range []string{"company_admin", "manager", "cashier"} {
		if _, err := companies.Create(as(role), map[string]any{"name": "Branch", "currency": "EGP"}); !apperr.IsForbidden(err) {
			t.Fatalf("%s adding a company: %v", role, err)
		}
	}
	for _, role := range []string{"tenant_admin", "owner"} {
		if _, err := companies.Create(as(role), map[string]any{"name": "Branch", "currency": "EGP"}); err != nil {
			t.Fatalf("%s adding a company: %v", role, err)
		}
	}
}

// A company with an open till, or the workspace's last active company, cannot
// be archived, switched off or deleted.
func TestCompanyClosingRefusedWhileInUse(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	for _, id := range []string{"c1", "c2"} {
		repo.Seed("Company", map[string]any{"id": id, "tenant_id": "t1", "name": "Co " + id, "currency": "EGP", "is_active": true, "archived": false})
	}
	repo.Seed("CashierSession", map[string]any{"id": "s1", "tenant_id": "t1", "company_id": "c2", "status": "open"})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	companies := newCompanyService(deps, nil)
	owner := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin"})

	if _, err := companies.Archive(owner, "c2"); !apperr.IsConflict(err) {
		t.Fatalf("archiving a company with an open till: %v", err)
	}
	if _, err := companies.Update(owner, "c2", map[string]any{"is_active": false}); !apperr.IsConflict(err) {
		t.Fatalf("switching off a company with an open till: %v", err)
	}
	if err := companies.Delete(owner, "c2"); !apperr.IsConflict(err) {
		t.Fatalf("deleting a company with an open till: %v", err)
	}
	if _, err := repo.Update(owner, "CashierSession", "s1", map[string]any{"status": "closed"}); err != nil {
		t.Fatalf("close session: %v", err)
	}
	if _, err := companies.Update(owner, "c2", map[string]any{"is_active": false}); err != nil {
		t.Fatalf("switching off a company with no open till: %v", err)
	}
	if _, err := companies.Update(owner, "c2", map[string]any{"is_active": false}); err != nil {
		t.Fatalf("re-saving an inactive company: %v", err)
	}
	if _, err := companies.Archive(owner, "c1"); !apperr.IsConflict(err) {
		t.Fatalf("archiving the last active company: %v", err)
	}
}
