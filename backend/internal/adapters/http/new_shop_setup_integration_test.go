//go:build integration

package http_test

import (
	"context"
	"math"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	payrollmodule "github.com/LinearBits/linear-erp/internal/modules/payroll"
	taxmodule "github.com/LinearBits/linear-erp/internal/modules/tax"
	taxrepo "github.com/LinearBits/linear-erp/internal/modules/tax/repository"
	taxservice "github.com/LinearBits/linear-erp/internal/modules/tax/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/localepack"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A newly provisioned company can trade at once: company.provisioned loads
// the standard chart (so the till's cash over/short posts) and creates the
// default tax zone at the rate given at signup. Redelivery adds nothing.
func TestCompanyProvisionedSetsUpLedgerAndTax(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "New Shop Tenant", "New Shop Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"tax_rules", "tax_zones", "posting_accounts", "chart_of_accounts", "audit_logs"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	financeRepo := finrepo.NewRepository(db)
	fin := financeservice.NewService(deps, financeRepo)
	tax := taxservice.NewService(deps, taxrepo.NewPostgresRepository(db, nil))

	bus := events.NewBus()
	financemodule.NewModule(fin, crudPort, financeRepo, nil, nil).RegisterSubscribers(bus)
	taxmodule.NewModule(deps, tax).RegisterSubscribers(bus)
	provisioned := events.Event{
		Type: events.CompanyProvisioned, TenantID: tenantID, CompanyID: companyID, EntityID: companyID,
		Payload: map[string]any{"sales_tax_rate": 15.0},
	}
	for range 2 {
		if ok, _ := bus.PublishSkipping(ctx, provisioned, nil); !ok {
			t.Fatal("a company.provisioned subscriber failed")
		}
	}

	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	overShort, err := fin.PostingAccount(scoped, tenantID, companyID, "cash_over_short")
	if err != nil || overShort == "" {
		t.Fatalf("cash over/short posting account = %q, %v; want the standard chart's account", overShort, err)
	}
	var accounts int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM chart_of_accounts WHERE tenant_id = $1 AND company_id = $2 AND account_code = '6710'`,
		tenantID, companyID).Scan(&accounts); err != nil || accounts != 1 {
		t.Fatalf("cash over/short accounts = %d, %v; want exactly one after redelivery", accounts, err)
	}

	lines, err := tax.LineTaxes(scoped, tenantID, companyID, []plugincaps.LineTaxInput{{Net: 100}})
	if err != nil || len(lines) != 1 || lines[0].Tax != 15 {
		t.Fatalf("line tax = %+v, %v; want 15 on 100 from the default zone", lines, err)
	}
	var zones, rules int
	if err := db.QueryRow(ctx, `SELECT (SELECT COUNT(*) FROM tax_zones WHERE tenant_id = $1 AND company_id = $2),
		(SELECT COUNT(*) FROM tax_rules WHERE tenant_id = $1 AND company_id = $2)`, tenantID, companyID).Scan(&zones, &rules); err != nil {
		t.Fatal(err)
	}
	if zones != 1 || rules != 1 {
		t.Fatalf("tax zones = %d, rules = %d; want one of each after redelivery", zones, rules)
	}
}

// A company provisioned in Egypt starts from the Egypt locale pack: the
// bilingual chart and its posting accounts, the Egypt VAT zone, and payroll's
// income-tax brackets. Redelivery adds nothing.
func TestCompanyProvisionedInEgyptAppliesTheLocalePack(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Egypt Shop Tenant", "Egypt Shop Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"tax_rules", "tax_zones", "posting_accounts", "chart_of_accounts", "payroll_tax_brackets", "audit_logs"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	if _, err := db.Exec(ctx, `UPDATE companies SET country = 'Egypt', currency = 'EGP' WHERE id = $1`, companyID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `DELETE FROM tax_zones WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID); err != nil {
		t.Fatal(err)
	}

	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	financeRepo := finrepo.NewRepository(db)
	fin := financeservice.NewService(deps, financeRepo)
	tax := taxservice.NewService(deps, taxrepo.NewPostgresRepository(db, nil))

	bus := events.NewBus()
	financemodule.NewModule(fin, crudPort, financeRepo, nil, nil).RegisterSubscribers(bus)
	taxmodule.NewModule(deps, tax).RegisterSubscribers(bus)
	payrollmodule.NewModule(deps).RegisterSubscribers(bus)
	provisioned := events.Event{
		Type: events.CompanyProvisioned, TenantID: tenantID, CompanyID: companyID, EntityID: companyID,
		Payload: map[string]any{"sales_tax_rate": 14.0, "sales_tax_name": "VAT", "country": "Egypt", "currency": "EGP"},
	}
	for range 2 {
		if ok, _ := bus.PublishSkipping(ctx, provisioned, nil); !ok {
			t.Fatal("a company.provisioned subscriber failed")
		}
	}

	eg := localepack.Egypt()
	var accounts int
	var cashName, vatPayableID string
	if err := db.QueryRow(ctx, `SELECT COUNT(*),
		MAX(account_name) FILTER (WHERE account_code = '1000'), MAX(id) FILTER (WHERE account_code = '2200')
		FROM chart_of_accounts WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID).Scan(&accounts, &cashName, &vatPayableID); err != nil {
		t.Fatal(err)
	}
	if accounts != len(eg.Accounts) || cashName != "الخزينة - Cash on Hand" {
		t.Fatalf("chart = %d accounts, cash named %q; want the pack's %d bilingual accounts once", accounts, cashName, len(eg.Accounts))
	}
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	if id, err := fin.PostingAccount(scoped, tenantID, companyID, "sales_tax_payable"); err != nil || id != vatPayableID {
		t.Fatalf("sales tax payable posting account = %q, %v; want account 2200 (%s)", id, err, vatPayableID)
	}

	var zones, rules int
	var zoneName, country string
	if err := db.QueryRow(ctx, `SELECT COUNT(*), MAX(name), MAX(country_code),
		(SELECT COUNT(*) FROM tax_rules WHERE tenant_id = $1 AND company_id = $2 AND code = 'VAT' AND rate = 14)
		FROM tax_zones WHERE tenant_id = $1 AND company_id = $2 AND is_default`, tenantID, companyID).Scan(&zones, &zoneName, &country, &rules); err != nil {
		t.Fatal(err)
	}
	if zones != 1 || zoneName != "Egypt" || country != "EG" || rules != 1 {
		t.Fatalf("default zones = %d (%q, %q) with %d VAT rules; want the pack's zone and rule once", zones, zoneName, country, rules)
	}
	lines, err := tax.LineTaxes(scoped, tenantID, companyID, []plugincaps.LineTaxInput{{Net: 100}})
	if err != nil || len(lines) != 1 || math.Abs(lines[0].Tax-14) > 1e-9 {
		t.Fatalf("line tax = %+v, %v; want 14 on 100", lines, err)
	}

	var brackets int
	if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM payroll_tax_brackets WHERE tenant_id = $1 AND company_id = $2`,
		tenantID, companyID).Scan(&brackets); err != nil {
		t.Fatal(err)
	}
	if brackets != len(eg.PayrollBrackets) {
		t.Fatalf("payroll tax brackets = %d, want the pack's %d once", brackets, len(eg.PayrollBrackets))
	}
}

// The company row, not the event, decides a company's locale pack, and each
// artifact follows the company's books: an EGP company naming no country is
// Egyptian (the chart, the VAT zone with its 14% rule, the EGP payroll
// brackets); an Egyptian company keeping USD books keeps the chart and VAT
// but not the EGP brackets; an event enqueued before the company was edited,
// or by an older build without the country and currency, resolves from the
// company as it is.
func TestCompanyProvisionedDecidesTheLocaleFromTheStoredCompany(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	eg := localepack.Egypt()
	for name, tc := range map[string]struct {
		country, currency string
		payload           map[string]any
		brackets          int
	}{
		"EGP books naming no country": {"", "EGP",
			map[string]any{"sales_tax_rate": 0.0, "sales_tax_name": "", "sales_tax_rate_chosen": false, "country": "", "currency": "EGP"},
			len(eg.PayrollBrackets)},
		"Egypt keeping USD books": {"Egypt", "USD",
			map[string]any{"sales_tax_rate": 14.0, "sales_tax_name": "VAT", "sales_tax_rate_chosen": true, "country": "Egypt", "currency": "USD"},
			0},
		"edited to Egypt before delivery": {"Egypt", "EGP",
			map[string]any{"sales_tax_rate": 15.0, "sales_tax_name": "VAT", "sales_tax_rate_chosen": false, "country": "Saudi Arabia", "currency": "SAR"},
			len(eg.PayrollBrackets)},
		"older build's event": {"Egypt", "EGP",
			map[string]any{"sales_tax_rate": 14.0, "sales_tax_name": "VAT"},
			len(eg.PayrollBrackets)},
	} {
		t.Run(name, func(t *testing.T) {
			db, ctx, cancel := openFlowIntegrationDB(t)
			defer cancel()
			tenantID, companyID := uuid.NewString(), uuid.NewString()
			testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Locale Tenant", "Locale Co")
			t.Cleanup(func() {
				bg := context.Background()
				for _, table := range []string{"tax_rules", "tax_zones", "posting_accounts", "chart_of_accounts", "payroll_tax_brackets", "audit_logs"} {
					_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
				}
				_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
				_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
			})
			if _, err := db.Exec(ctx, `UPDATE companies SET country = NULLIF($2, ''), currency = $3 WHERE id = $1`,
				companyID, tc.country, tc.currency); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(ctx, `DELETE FROM tax_zones WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID); err != nil {
				t.Fatal(err)
			}

			crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
			deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
			financeRepo := finrepo.NewRepository(db)
			fin := financeservice.NewService(deps, financeRepo)
			tax := taxservice.NewService(deps, taxrepo.NewPostgresRepository(db, nil))
			bus := events.NewBus()
			financemodule.NewModule(fin, crudPort, financeRepo, nil, nil).RegisterSubscribers(bus)
			taxmodule.NewModule(deps, tax).RegisterSubscribers(bus)
			payrollmodule.NewModule(deps).RegisterSubscribers(bus)
			provisioned := events.Event{Type: events.CompanyProvisioned, TenantID: tenantID, CompanyID: companyID, EntityID: companyID, Payload: tc.payload}
			for range 2 {
				if ok, _ := bus.PublishSkipping(ctx, provisioned, nil); !ok {
					t.Fatal("a company.provisioned subscriber failed")
				}
			}

			var accounts int
			var cashName string
			if err := db.QueryRow(ctx, `SELECT COUNT(*), COALESCE(MAX(account_name) FILTER (WHERE account_code = '1000'), '')
				FROM chart_of_accounts WHERE tenant_id = $1 AND company_id = $2`, tenantID, companyID).Scan(&accounts, &cashName); err != nil {
				t.Fatal(err)
			}
			if accounts != len(eg.Accounts) || cashName != "الخزينة - Cash on Hand" {
				t.Fatalf("chart = %d accounts, cash named %q; want the pack's %d bilingual accounts", accounts, cashName, len(eg.Accounts))
			}
			var zones, rules int
			var zoneName, zoneCountry string
			if err := db.QueryRow(ctx, `SELECT COUNT(*), COALESCE(MAX(name), ''), COALESCE(MAX(country_code), ''),
				(SELECT COUNT(*) FROM tax_rules WHERE tenant_id = $1 AND company_id = $2 AND code = 'VAT' AND rate = 14)
				FROM tax_zones WHERE tenant_id = $1 AND company_id = $2 AND is_default`, tenantID, companyID).Scan(&zones, &zoneName, &zoneCountry, &rules); err != nil {
				t.Fatal(err)
			}
			if zones != 1 || zoneName != "Egypt" || zoneCountry != "EG" || rules != 1 {
				t.Fatalf("default zones = %d (%q, %q) with %d 14%% VAT rules; want the pack's zone and its rule", zones, zoneName, zoneCountry, rules)
			}
			var brackets int
			if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM payroll_tax_brackets WHERE tenant_id = $1 AND company_id = $2`,
				tenantID, companyID).Scan(&brackets); err != nil {
				t.Fatal(err)
			}
			if brackets != tc.brackets {
				t.Fatalf("payroll tax brackets = %d, want %d", brackets, tc.brackets)
			}
		})
	}
}
