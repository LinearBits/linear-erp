package repository

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
)

func TestCloneTaxCacheHelpers(t *testing.T) {
	t.Parallel()
	z := &types.TaxZone{}
	z.ID = "z1"
	z.Name = "Default"
	cp := cloneTaxZone(z)
	if cp == z {
		t.Fatal("cloneTaxZone must return a distinct pointer")
	}
	cp.Name = "mutated"
	if z.Name != "Default" {
		t.Fatal("mutating clone must not affect cached zone")
	}

	r1 := &types.TaxRule{}
	r1.ID = "r1"
	r1.Rate = 10
	cloned := cloneTaxRules([]*types.TaxRule{r1})
	if cloned[0] == r1 {
		t.Fatal("cloneTaxRules must copy rule pointers")
	}
	cloned[0].Rate = 99
	if r1.Rate != 10 {
		t.Fatal("mutating cloned rules must not affect cache")
	}
}
