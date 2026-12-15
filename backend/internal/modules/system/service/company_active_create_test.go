package service

import "testing"

// A company is created active; it is closed afterwards, through the checks
// closing one runs (open tills, the last active company).
func TestCompanyCannotBeCreatedInactive(t *testing.T) {
	if err := normalizeCompanyActive(map[string]any{"is_active": false}, true); err == nil {
		t.Fatal("creating a company already inactive must be refused")
	}
	created := map[string]any{}
	if err := normalizeCompanyActive(created, true); err != nil || created["is_active"] != true {
		t.Fatalf("a new company without is_active = %#v, err = %v", created["is_active"], err)
	}
	if err := normalizeCompanyActive(map[string]any{"is_active": true}, true); err != nil {
		t.Fatalf("an active new company: %v", err)
	}
	// Closing an existing one is an update, guarded elsewhere.
	if err := normalizeCompanyActive(map[string]any{"is_active": false}, false); err != nil {
		t.Fatalf("an update to inactive: %v", err)
	}
}
