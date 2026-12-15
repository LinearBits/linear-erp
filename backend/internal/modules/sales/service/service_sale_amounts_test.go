package service

import (
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestSaleAmounts(t *testing.T) {
	if err := validateSaleAmounts(decimal.NewFromInt(10), decimal.NewFromInt(-1), decimal.Zero); err == nil {
		t.Fatal("expected negative tax")
	}
	if err := validateSaleAmounts(decimal.NewFromInt(1), decimal.Zero, decimal.NewFromInt(-1)); err == nil {
		t.Fatal("expected negative discount")
	}
	if err := validateSaleAmounts(decimal.NewFromInt(1), decimal.Zero, decimal.Zero); err != nil {
		t.Fatal(err)
	}
	total := resolvedSaleTotal(decimal.NewFromInt(10), decimal.NewFromInt(2), decimal.NewFromInt(1), decimal.Zero)
	if !total.Equal(decimal.NewFromInt(11)) {
		t.Fatalf("total = %s", total)
	}
	if saleCurrencyOrDefault("") != "" || saleCurrencyOrDefault(" egp ") != "EGP" {
		t.Fatal("currency")
	}
	id := saleID("t1", "c1", "idem")
	if _, err := uuid.Parse(id); err != nil || id != saleID("t1", "c1", "idem") {
		t.Fatalf("sale id %q is not a stable uuid", id)
	}
	if id == saleID("t2", "c1", "idem") || id == saleID("t1", "c1", "idem2") {
		t.Fatal("sale ids must differ across tenants and keys")
	}
}
