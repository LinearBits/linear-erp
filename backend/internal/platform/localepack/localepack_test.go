package localepack

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/countrydefaults"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A company's pack gives its chart and VAT zone whatever currency it keeps
// its books in, and its payroll brackets only when the books are in the
// pack's currency: the bands are EGP amounts.
func TestForCompany(t *testing.T) {
	for _, tc := range []struct {
		country, currency string
		egypt, brackets   bool
	}{
		{"Egypt", "EGP", true, true},
		{"EG", "USD", true, false},
		{" مصر ", "", true, false},
		{"", "EGP", true, true},
		{"", " egp ", true, true},
		{"", "USD", false, false},
		{"", "", false, false},
		{"Saudi Arabia", "EGP", false, false},
		{"Atlantis", "EGP", false, false},
	} {
		got, ok := ForCompany(tc.country, tc.currency)
		if ok != tc.egypt || (ok && got != Egypt()) {
			t.Errorf("ForCompany(%q, %q) = %v, %v; want Egypt %v", tc.country, tc.currency, got, ok, tc.egypt)
		}
		company := Company{Country: tc.country, Currency: tc.currency}
		if l, ok := company.Locale(); ok != tc.egypt || (ok && l != Egypt()) {
			t.Errorf("%+v.Locale() = %v, %v; want Egypt %v", company, l, ok, tc.egypt)
		}
		if brackets := company.PayrollBrackets(); (len(brackets) > 0) != tc.brackets ||
			(tc.brackets && len(brackets) != len(Egypt().PayrollBrackets)) {
			t.Errorf("%+v.PayrollBrackets() = %d brackets; want the pack's: %v", company, len(brackets), tc.brackets)
		}
	}
}

// A company charges its country's standard sales tax, or its pack's when it
// has a pack only by its EGP books.
func TestStandardSalesTax(t *testing.T) {
	for _, tc := range []struct {
		country, currency string
		rate              float64
		name              string
		ok                bool
	}{
		{"Egypt", "USD", 14, "VAT", true},
		{"", "EGP", 14, "VAT", true},
		{"Saudi Arabia", "SAR", 15, "VAT", true},
		{"Kuwait", "KWD", 0, "", true},
		{"Atlantis", "EGP", 0, "", false},
		{"", "USD", 0, "", false},
	} {
		rate, name, ok := Company{Country: tc.country, Currency: tc.currency}.StandardSalesTax()
		if rate != tc.rate || name != tc.name || ok != tc.ok {
			t.Errorf("StandardSalesTax(%q, %q) = %v %q %v; want %v %q %v", tc.country, tc.currency, rate, name, ok, tc.rate, tc.name, tc.ok)
		}
	}
}

type companyRows map[string]map[string]any

func (r companyRows) Get(_ context.Context, entity, id string) (map[string]any, error) {
	if id == "unreadable" {
		return nil, errors.New("connection reset")
	}
	row, ok := r[id]
	if !ok {
		return nil, apperr.NotFound(entity, id)
	}
	return row, nil
}

// The provisioning subscribers decide from the company row as it is stored.
func TestLoadCompany(t *testing.T) {
	rows := companyRows{
		"eg":    {"id": "eg", "country": " Egypt ", "currency": "EGP"},
		"plain": {"id": "plain", "country": nil, "currency": "USD"},
	}
	ctx := context.Background()
	if got, err := LoadCompany(ctx, rows, "eg"); err != nil || got != (Company{Country: "Egypt", Currency: "EGP"}) {
		t.Fatalf("eg = %+v, %v", got, err)
	}
	if got, err := LoadCompany(ctx, rows, "plain"); err != nil || got != (Company{Currency: "USD"}) {
		t.Fatalf("plain = %+v, %v", got, err)
	}
	if got, err := LoadCompany(ctx, rows, "gone"); err != nil || got != (Company{}) {
		t.Fatalf("a company whose row is gone = %+v, %v; want no country or currency", got, err)
	}
	if _, err := LoadCompany(ctx, rows, "unreadable"); err == nil {
		t.Fatal("a failed read must fail, so the event is retried")
	}
}

// The embedded pack is whole, and it agrees with the country defaults a new
// Egyptian company's currency and signup tax rate come from.
func TestEgyptPack(t *testing.T) {
	eg := Egypt()
	if eg.Package != "@linearbits/locale-egypt" || eg.Version == "" || len(eg.Accounts) == 0 ||
		len(eg.PostingAccounts) == 0 || len(eg.PayrollBrackets) == 0 {
		t.Fatalf("pack = %s@%s with %d accounts, %d posting accounts, %d brackets",
			eg.Package, eg.Version, len(eg.Accounts), len(eg.PostingAccounts), len(eg.PayrollBrackets))
	}
	d, _ := countrydefaults.Lookup(eg.Country)
	zone, ok := eg.DefaultTaxZone()
	if !ok || zone.CountryCode != d.ISO2 || eg.Currency != d.Currency {
		t.Fatalf("default zone %+v, currency %s; country defaults %+v", zone, eg.Currency, d)
	}
	if len(zone.Rules) != 1 || zone.Rules[0].Rate != d.TaxRate || zone.Rules[0].Code != d.TaxName {
		t.Fatalf("zone rules %+v disagree with the country's %v%% %s", zone.Rules, d.TaxRate, d.TaxName)
	}
	codes := map[string]bool{}
	for _, a := range eg.Accounts {
		if codes[a.Code] || a.Name() != a.NameAr+" - "+a.NameEn {
			t.Fatalf("account %+v", a)
		}
		codes[a.Code] = true
	}
	top := eg.PayrollBrackets[len(eg.PayrollBrackets)-1]
	if top.UpTo != nil {
		t.Fatalf("top bracket %+v has an upper bound", top)
	}
}
