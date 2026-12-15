package customers

import (
	"testing"
)

func TestCustomersManifestCustomerLifecycle(t *testing.T) {
	t.Parallel()
	var found bool
	for _, e := range customersManifest.Entities {
		if e.Name != "customer" {
			continue
		}
		found = true
		if e.DefaultStatus != "active" {
			t.Fatalf("DefaultStatus = %q, want active", e.DefaultStatus)
		}
		want := []string{"active", "inactive", "vip", "blocked"}
		if len(e.AllowedStatuses) != len(want) {
			t.Fatalf("AllowedStatuses = %#v, want %#v", e.AllowedStatuses, want)
		}
		for i, s := range want {
			if e.AllowedStatuses[i] != s {
				t.Fatalf("AllowedStatuses[%d] = %q, want %q", i, e.AllowedStatuses[i], s)
			}
		}
	}
	if !found {
		t.Fatal("customer entity missing from customers manifest")
	}
}

func TestCustomersManifestGroupUsesActiveFlag(t *testing.T) {
	t.Parallel()
	for _, entity := range customersManifest.Entities {
		if entity.Name != "customergroup" {
			continue
		}
		if entity.DefaultStatus != "active" {
			t.Fatalf("DefaultStatus = %q, want active", entity.DefaultStatus)
		}
		want := []string{"active", "inactive"}
		if len(entity.AllowedStatuses) != len(want) {
			t.Fatalf("AllowedStatuses = %#v", entity.AllowedStatuses)
		}
		found := false
		for _, field := range entity.AllowedFilterFields {
			if field == "is_active" {
				found = true
			}
		}
		if !found {
			t.Fatalf("filters %v missing is_active", entity.AllowedFilterFields)
		}
		return
	}
	t.Fatal("customergroup entity missing from customers manifest")
}

func TestCustomersManifestSegmentHasNoMetricStatus(t *testing.T) {
	t.Parallel()
	for _, entity := range customersManifest.Entities {
		if entity.Name != "customersegment" {
			continue
		}
		if entity.DefaultStatus != "active" {
			t.Fatalf("DefaultStatus = %q, want active", entity.DefaultStatus)
		}
		want := []string{"active", "inactive"}
		if len(entity.AllowedStatuses) != len(want) {
			t.Fatalf("AllowedStatuses = %#v", entity.AllowedStatuses)
		}
		return
	}
	t.Fatal("customersegment entity missing from customers manifest")
}

func TestCustomersManifestTransactionIsReadOnly(t *testing.T) {
	t.Parallel()
	for _, entity := range customersManifest.Entities {
		if entity.Name != "customertransaction" {
			continue
		}
		if !entity.ReadOnly {
			t.Fatal("customer transaction must be read-only")
		}
		if entity.DefaultStatus != "" || len(entity.AllowedStatuses) != 0 {
			t.Fatalf("customer transaction must not declare statuses, got %q %#v", entity.DefaultStatus, entity.AllowedStatuses)
		}
		return
	}
	t.Fatal("customertransaction entity missing from customers manifest")
}

func TestCustomersManifestInteractionIsALog(t *testing.T) {
	t.Parallel()
	for _, entity := range customersManifest.Entities {
		if entity.Name != "customerinteraction" {
			continue
		}
		if entity.DefaultStatus != "" || len(entity.AllowedStatuses) != 0 {
			t.Fatalf("interaction must not declare statuses, got %q %#v", entity.DefaultStatus, entity.AllowedStatuses)
		}
		found := map[string]bool{"entity_type": false, "entity_id": false}
		for _, field := range entity.AllowedFilterFields {
			if _, ok := found[field]; ok {
				found[field] = true
			}
		}
		for field, ok := range found {
			if !ok {
				t.Fatalf("filters %v missing %q", entity.AllowedFilterFields, field)
			}
		}
		return
	}
	t.Fatal("customerinteraction entity missing from customers manifest")
}
