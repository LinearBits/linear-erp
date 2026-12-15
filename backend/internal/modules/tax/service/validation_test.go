package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestTaxRuleNormalizer(t *testing.T) {
	own := &types.TaxZone{}
	own.ID, own.TenantID, own.CompanyID = "z1", "t1", "c1"
	other := &types.TaxZone{}
	other.ID, other.TenantID, other.CompanyID = "z2", "t1", "c2"
	repo := &fakeRepo{zonesByID: map[string]*types.TaxZone{"z1": own, "z2": other}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	tests := []struct {
		name    string
		update  bool
		data    map[string]any
		wantErr bool
	}{
		{name: "valid create", data: map[string]any{"name": "VAT", "rate": "14", "tax_zone_id": "z1", "priority": 1.0}},
		{name: "create without zone", data: map[string]any{"name": "VAT", "rate": 14.0}, wantErr: true},
		{name: "create without rate", data: map[string]any{"name": "VAT", "tax_zone_id": "z1"}, wantErr: true},
		{name: "rate above 100", data: map[string]any{"name": "VAT", "rate": 140.0, "tax_zone_id": "z1"}, wantErr: true},
		{name: "negative rate", data: map[string]any{"name": "VAT", "rate": -1.0, "tax_zone_id": "z1"}, wantErr: true},
		{name: "negative priority", data: map[string]any{"name": "VAT", "rate": 5.0, "tax_zone_id": "z1", "priority": -2.0}, wantErr: true},
		{name: "another company's zone", data: map[string]any{"name": "VAT", "rate": 5.0, "tax_zone_id": "z2"}, wantErr: true},
		{name: "partial update of rate", update: true, data: map[string]any{"rate": 10.0}},
		{name: "update clearing the zone", update: true, data: map[string]any{"tax_zone_id": ""}, wantErr: true},
		{name: "update of rate out of range", update: true, data: map[string]any{"rate": 101.0}, wantErr: true},
		{name: "status is not a rule field", data: map[string]any{"name": "VAT", "rate": 14.0, "tax_zone_id": "z1", "status": "applied"}, wantErr: true},
		{name: "posted amount is not a rule field", data: map[string]any{"name": "VAT", "rate": 14.0, "tax_zone_id": "z1", "amount": 3.0}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := taxRuleNormalizer(repo, tt.update)(ctx, tt.data)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestNormalizeTaxZone(t *testing.T) {
	data := map[string]any{"name": " Cairo ", "country_code": " eg "}
	if err := normalizeTaxZone(data, false); err != nil {
		t.Fatal(err)
	}
	if data["country_code"] != "EG" || data["status"] != "active" {
		t.Fatalf("zone = %#v", data)
	}
	if err := normalizeTaxZone(map[string]any{"name": "Egypt", "tax_rate": 14}, false); err == nil {
		t.Fatal("a zone must not store a rate")
	}
	if err := normalizeTaxZone(map[string]any{"name": "Egypt", "status": "pending"}, false); err == nil {
		t.Fatal("pending is not a zone status")
	}
	inactive := map[string]any{"name": "Egypt", "status": "INACTIVE"}
	if err := normalizeTaxZone(inactive, false); err != nil {
		t.Fatal(err)
	}
	if inactive["status"] != "inactive" {
		t.Fatalf("status = %v", inactive["status"])
	}
	if err := normalizeTaxZone(map[string]any{"country_code": "EG"}, false); err == nil {
		t.Fatal("a zone without a name must be rejected")
	}
	if err := normalizeTaxZone(map[string]any{"city": "Giza"}, true); err != nil {
		t.Fatalf("partial update: %v", err)
	}
}
