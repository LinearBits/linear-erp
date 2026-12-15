package service

import (
	"context"
	"testing"
)

func TestNormalizeVendorCreate_DefaultsToCompanyCurrencyAndNet30(t *testing.T) {
	svc, repo := vendorsServiceWith(t)
	repo.Seed("Company", map[string]any{"id": "co-1", "name": "Noor", "currency": "EGP"})
	data := map[string]any{"name": "Cairo Beverages", "company_id": "co-1"}
	if err := svc.NormalizeCreate(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if data["currency"] != "EGP" || data["payment_terms"] != "net_30" {
		t.Fatalf("defaults = currency %v, terms %v", data["currency"], data["payment_terms"])
	}
	chosen := map[string]any{"name": "Gulf Imports", "company_id": "co-1", "currency": "usd", "payment_terms": "net_60"}
	if err := svc.NormalizeCreate(context.Background(), chosen); err != nil {
		t.Fatal(err)
	}
	if chosen["currency"] != "USD" || chosen["payment_terms"] != "net_60" {
		t.Fatalf("explicit values overwritten: %v %v", chosen["currency"], chosen["payment_terms"])
	}
}
