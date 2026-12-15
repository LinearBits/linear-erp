package authcore

import "testing"

func TestIsActionDeniedByRestrictions(t *testing.T) {
	restrictions := map[string]any{
		"deny": map[string]any{
			"product": []any{"delete", "create"},
			"*":       []any{"admin"},
		},
	}
	if isActionDeniedByRestrictions(restrictions, "product", ActionView) {
		t.Fatal("view should not be denied")
	}
	if !isActionDeniedByRestrictions(restrictions, "product", ActionDelete) {
		t.Fatal("delete should be denied for product")
	}
	if !isActionDeniedByRestrictions(restrictions, "customer", ActionAdmin) {
		t.Fatal("admin should be denied via wildcard")
	}
	if isActionDeniedByRestrictions(map[string]any{}, "product", ActionDelete) {
		t.Fatal("empty restrictions should not deny")
	}
}

func TestIsActionDeniedByRestrictions_UnknownShapesDeny(t *testing.T) {
	for name, restrictions := range map[string]map[string]any{
		"unknown root key":     {"denied": map[string]any{"product": []any{"delete"}}},
		"extra root key":       {"deny": map[string]any{}, "allow": map[string]any{"product": "view"}},
		"deny not an object":   {"deny": []any{"product"}},
		"actions not a list":   {"deny": map[string]any{"customer": map[string]any{"delete": true}}},
		"non-string in a list": {"deny": map[string]any{"customer": []any{"delete", 1}}},
	} {
		if !isActionDeniedByRestrictions(restrictions, "product", ActionView) {
			t.Errorf("%s: expected deny", name)
		}
	}
}

func TestViewerDistinctFromReadOnly(t *testing.T) {
	if !HasPermission("viewer", "employee", ActionView) {
		t.Error("viewer should view employees")
	}
	if HasPermission("read_only", "employee", ActionView) {
		t.Error("read_only should not view employees")
	}
	if !HasPermission("read_only", "hr", ActionView) {
		t.Error("read_only should pass hr:view route gate without employee API access")
	}
	if !HasPermission("viewer", "companies", ActionView) {
		t.Error("viewer should view companies nav surface")
	}
	if !HasPermission("read_only", "companies", ActionView) {
		t.Error("read_only should view companies nav surface")
	}
}

func TestCashierCompaniesView(t *testing.T) {
	if !HasPermission("cashier", "companies", ActionView) {
		t.Error("cashier should view companies for CompanyHub route gate")
	}
}
