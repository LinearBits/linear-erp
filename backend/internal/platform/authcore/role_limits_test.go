package authcore

import (
	"reflect"
	"testing"
)

func TestGetRoleLimits_KnownRoles(t *testing.T) {
	cases := []struct {
		role      string
		wantVoid  bool
		wantMax   float64
		wantStock bool
	}{
		{"platform_admin", true, 100, true},
		{"tenant_admin", true, 100, true},
		{"company_admin", true, 100, true},
		{"manager", true, 50, true},
		{"supervisor", true, 25, false},
		{"cashier", false, 10, false},
		{"sales_rep", false, 15, false},
		{"inventory_manager", false, 0, true},
		{"inventory_staff", false, 0, true},
		{"viewer", false, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.role, func(t *testing.T) {
			limits := GetRoleLimits(tc.role)
			if limits.CanVoidSale != tc.wantVoid {
				t.Errorf("%s: CanVoidSale = %v, want %v", tc.role, limits.CanVoidSale, tc.wantVoid)
			}
			if limits.MaxDiscountPercent != tc.wantMax {
				t.Errorf("%s: MaxDiscountPercent = %v, want %v", tc.role, limits.MaxDiscountPercent, tc.wantMax)
			}
			if limits.CanAdjustStock != tc.wantStock {
				t.Errorf("%s: CanAdjustStock = %v, want %v", tc.role, limits.CanAdjustStock, tc.wantStock)
			}
		})
	}
}

func TestGetRoleLimits_UnknownRole(t *testing.T) {
	limits := GetRoleLimits("nonexistent_role")
	viewer := GetRoleLimits("viewer")
	if !reflect.DeepEqual(limits, viewer) {
		t.Errorf("unknown role should default to viewer limits, got %+v", limits)
	}
}

func TestGetRoleLimits_TenantAdminAliases(t *testing.T) {
	admin := GetRoleLimits("tenant_admin")
	for _, role := range []string{"owner", "admin"} {
		if got := GetRoleLimits(role); !reflect.DeepEqual(got, admin) {
			t.Errorf("%s limits = %+v, want tenant_admin's", role, got)
		}
	}
}

// A custom role's base type is stored by more than one writer; one stored as
// typed ("Manager", " manager ") used to fall to the viewer limits.
func TestGetRoleLimits_IgnoresCaseAndSpaces(t *testing.T) {
	want := GetRoleLimits("manager")
	if !want.CanRefund {
		t.Fatal("manager is expected to refund; the test needs a role that differs from viewer")
	}
	for _, role := range []string{"Manager", " manager ", "MANAGER"} {
		if got := GetRoleLimits(role); !reflect.DeepEqual(got, want) {
			t.Errorf("GetRoleLimits(%q) = %+v, want the manager limits %+v", role, got, want)
		}
	}
}

// VoidSale lets a caller void on their own only when the role holds sale:void
// AND the void limit. A role with the grant but not the limit (the supervisor
// was one) was told "a supervisor must approve voiding this sale" and could
// not approve its own request either.
func TestRoleLimits_VoidGrantCarriesVoidLimit(t *testing.T) {
	roleRegistryMu.RLock()
	roles := make([]string, 0, len(roleRegistry))
	for role := range roleRegistry {
		roles = append(roles, role)
	}
	roleRegistryMu.RUnlock()
	for _, role := range roles {
		if HasPermission(role, "sale", ActionVoid) && !GetRoleLimits(role).CanVoidSale {
			t.Errorf("%s holds sale:void but its role limit refuses voiding", role)
		}
	}
}
