package cache

import "testing"

func TestEntityListCache_onlyReferenceData(t *testing.T) {
	if got := entityListTTL(defaultConfig()); got != ReadOnlyTTL {
		t.Fatalf("list TTL = %v want %v", got, ReadOnlyTTL)
	}
	for _, entity := range []string{"Category", "TaxRule", "Warehouse"} {
		if !IsCacheableEntity(entity) {
			t.Errorf("%s lists should be cacheable", entity)
		}
	}
	for _, entity := range []string{"Sale", "Invoice", "StockLevel", "Product", "LeaveRequest"} {
		if IsCacheableEntity(entity) {
			t.Errorf("%s lists must not be cached", entity)
		}
	}
}
