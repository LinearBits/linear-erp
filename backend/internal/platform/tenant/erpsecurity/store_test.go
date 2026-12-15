package erpsecurity

import (
	"context"
	"testing"
)

func TestNilStoreGetReturnsEmptySettings(t *testing.T) {
	var store *Store

	settings, err := store.Get(context.Background(), "tenant-1")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if settings.TenantID != "tenant-1" || len(settings.AllowedCIDRs) != 0 {
		t.Fatalf("Get() = %#v, want empty tenant settings", settings)
	}

	store.InvalidateCache("tenant-1")
	store.InvalidateCache("")
}

func TestSettingsAllowsClientIPHonorsSurfaceEnforcement(t *testing.T) {
	settings := Settings{
		AllowedCIDRs: []string{"203.0.113.0/24"},
		EnforceOnWeb: true,
		EnforceOnAPI: false,
	}

	if !settings.AllowsClientIP("203.0.113.10", "web") {
		t.Fatal("expected allowed web IP inside CIDR")
	}
	if settings.AllowsClientIP("198.51.100.10", "web") {
		t.Fatal("expected rejected web IP outside CIDR")
	}
	if !settings.AllowsClientIP("198.51.100.10", "api") {
		t.Fatal("api surface should allow when API enforcement is disabled")
	}
	if settings.AllowsClientIP("198.51.100.10", "unknown") {
		t.Fatal("unknown enforced surface should reject IP outside CIDR")
	}
}

func TestSettingsAllowsClientIPAllowsWhenCIDRsEmpty(t *testing.T) {
	settings := Settings{EnforceOnWeb: true, EnforceOnAPI: true}

	if !settings.AllowsClientIP("198.51.100.10", "web") {
		t.Fatal("empty CIDR list should allow web IP")
	}
	if !settings.AllowsClientIP("198.51.100.10", "api") {
		t.Fatal("empty CIDR list should allow api IP")
	}
}
