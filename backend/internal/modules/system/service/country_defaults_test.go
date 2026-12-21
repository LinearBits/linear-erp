package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/system/types"
)

func TestProvisionRequestTakesEgyptDefaults(t *testing.T) {
	req := types.ProvisionTenantRequest{StoreName: "Noor", Host: "noor", Country: "EG"}
	req.Normalize()
	if req.Country != "Egypt" || req.Currency != "EGP" || req.Timezone != "Africa/Cairo" {
		t.Fatalf("location defaults = %q %q %q", req.Country, req.Currency, req.Timezone)
	}
	if req.SalesTaxRate == nil || *req.SalesTaxRate != 14 || req.SalesTaxName() != "VAT" {
		t.Fatalf("tax default = %v %q", req.SalesTaxRate, req.SalesTaxName())
	}
	if req.PricesIncludeTax == nil || !*req.PricesIncludeTax {
		t.Fatal("Egyptian prices include VAT by default")
	}
}

func TestProvisionRequestKeepsWhatTheOwnerChose(t *testing.T) {
	req := types.ProvisionTenantRequest{
		StoreName: "Noor", Host: "noor", Country: "Egypt", Currency: "USD", Timezone: "UTC",
		SalesTaxRate: new(0.0), PricesIncludeTax: new(false),
	}
	req.Normalize()
	if req.Currency != "USD" || req.Timezone != "UTC" || *req.SalesTaxRate != 0 || *req.PricesIncludeTax {
		t.Fatalf("owner choices overwritten: %+v", req)
	}
}

// An EGP shop naming no country is Egyptian (localepack.ForCompany), so an
// omitted rate is the Egypt pack's 14% VAT; the owner's own rate stands and
// is reported as chosen, so tax does not replace it.
func TestProvisionRequestEGPShopTakesThePackTax(t *testing.T) {
	req := types.ProvisionTenantRequest{StoreName: "Noor", Host: "noor", Currency: "egp"}
	req.Normalize()
	req.Normalize()
	if *req.SalesTaxRate != 14 || req.SalesTaxName() != "VAT" || req.SalesTaxRateChosen() {
		t.Fatalf("EGP shop tax default = %v %q chosen=%v", *req.SalesTaxRate, req.SalesTaxName(), req.SalesTaxRateChosen())
	}
	own := types.ProvisionTenantRequest{StoreName: "Noor", Host: "noor", Currency: "EGP", SalesTaxRate: new(0.0)}
	own.Normalize()
	if *own.SalesTaxRate != 0 || !own.SalesTaxRateChosen() {
		t.Fatalf("owner's rate = %v chosen=%v", *own.SalesTaxRate, own.SalesTaxRateChosen())
	}
}

func TestProvisionRequestUnknownCountryChargesNoTax(t *testing.T) {
	req := types.ProvisionTenantRequest{StoreName: "Noor", Host: "noor", Currency: "USD"}
	req.Normalize()
	if *req.SalesTaxRate != 0 || *req.PricesIncludeTax || req.Timezone != "UTC" {
		t.Fatalf("unknown country defaults = %+v", req)
	}
}

func TestNewCompanyTakesCountryDefaults(t *testing.T) {
	data := map[string]any{"name": "Noor Branch", "country": "Egypt"}
	if err := normalizeCompany(data, true); err != nil {
		t.Fatal(err)
	}
	if data["currency"] != "EGP" || data["timezone"] != "Africa/Cairo" || data["prices_include_tax"] != true {
		t.Fatalf("company defaults = %v", data)
	}
	kept := map[string]any{"name": "Noor", "country": "Egypt", "currency": "usd", "prices_include_tax": false}
	if err := normalizeCompany(kept, true); err != nil {
		t.Fatal(err)
	}
	if kept["currency"] != "USD" || kept["prices_include_tax"] != false {
		t.Fatalf("explicit values overwritten: %v", kept)
	}
	if err := normalizeCompany(map[string]any{"name": "X"}, true); err == nil {
		t.Fatal("a company with no country and no currency still needs a currency")
	}
}
