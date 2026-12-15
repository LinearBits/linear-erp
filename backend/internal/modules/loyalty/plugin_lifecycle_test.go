package loyalty

import "testing"

func TestLoyaltyProgramLifecycle(t *testing.T) {
	t.Parallel()
	var found bool
	for _, e := range pluginManifest.Entities {
		if e.Name != "loyaltyprogram" {
			continue
		}
		found = true
		if e.DefaultStatus != "active" {
			t.Fatalf("DefaultStatus = %q, want active", e.DefaultStatus)
		}
		want := []string{"draft", "active", "inactive"}
		if len(e.AllowedStatuses) != len(want) {
			t.Fatalf("AllowedStatuses = %#v, want %#v", e.AllowedStatuses, want)
		}
		for i, s := range want {
			if e.AllowedStatuses[i] != s {
				t.Fatalf("AllowedStatuses[%d] = %q, want %q", i, e.AllowedStatuses[i], s)
			}
		}
		if len(e.RequiredFields) != 1 || e.RequiredFields[0] != "name" {
			t.Fatalf("RequiredFields = %#v", e.RequiredFields)
		}
	}
	if !found {
		t.Fatal("loyaltyprogram missing from the loyalty manifest")
	}
}

func TestLoyaltyRewardLifecycle(t *testing.T) {
	t.Parallel()
	var found bool
	for _, e := range pluginManifest.Entities {
		if e.Name != "loyaltyreward" {
			continue
		}
		found = true
		if e.DefaultStatus != "available" {
			t.Fatalf("DefaultStatus = %q, want available", e.DefaultStatus)
		}
		want := []string{"available", "redeemed", "expired", "cancelled"}
		if len(e.AllowedStatuses) != len(want) {
			t.Fatalf("AllowedStatuses = %#v, want %#v", e.AllowedStatuses, want)
		}
		for i, s := range want {
			if e.AllowedStatuses[i] != s {
				t.Fatalf("AllowedStatuses[%d] = %q, want %q", i, e.AllowedStatuses[i], s)
			}
		}
		if len(e.RestrictedFields) != 1 || e.RestrictedFields[0] != "redeemed_at" {
			t.Fatalf("RestrictedFields = %#v", e.RestrictedFields)
		}
	}
	if !found {
		t.Fatal("loyaltyreward missing from the loyalty manifest")
	}
}
