package authcore

import (
	"testing"
	"time"
)

func TestIsActiveUserStatus(t *testing.T) {
	cases := []struct {
		status string
		want   bool
	}{
		{"active", true},
		{"", true},
		{"inactive", false},
		{"suspended", false},
		{"deleted", false},
		{"deactivated", false},
	}
	for _, tc := range cases {
		if got := IsActiveUserStatus(tc.status); got != tc.want {
			t.Fatalf("status=%q: got %v want %v", tc.status, got, tc.want)
		}
	}
}

func TestForgetTenantUserStatus_DropsOnlyThatTenant(t *testing.T) {
	now := time.Now()
	userStatusDecisionCache.Set(now, "tenant-a/u1", userStatus{})
	userStatusDecisionCache.Set(now, "tenant-a/u2", userStatus{})
	userStatusDecisionCache.Set(now, "tenant-b/u1", userStatus{})
	t.Cleanup(func() { userStatusDecisionCache.RemoveWhere(func(string) bool { return true }) })

	ForgetTenantUserStatus("tenant-a")

	for _, key := range []string{"tenant-a/u1", "tenant-a/u2"} {
		if _, ok := userStatusDecisionCache.Get(now, key); ok {
			t.Fatalf("%s still cached after the tenant changed", key)
		}
	}
	if _, ok := userStatusDecisionCache.Get(now, "tenant-b/u1"); !ok {
		t.Fatal("another tenant's decision was dropped")
	}
	ForgetTenantUserStatus("") // no tenant: a no-op, never a wipe of tenantless keys
}
