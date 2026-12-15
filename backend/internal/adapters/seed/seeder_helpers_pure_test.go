package seed

import (
	"strings"
	"testing"
)

func TestValidateSeedColumnRejectsUnstorableFields(t *testing.T) {
	cols := map[string]bool{"id": true}
	if err := validateSeedColumn("ops/items.json", "items", "id", cols); err != nil {
		t.Fatalf("known field: %v", err)
	}
	if err := validateSeedColumn("ops/items.json", "items", "missing", cols); err == nil || !strings.Contains(err.Error(), "not a column") {
		t.Fatalf("unknown field = %v, want a mapping error", err)
	}
	if err := validateSeedColumn("ops/items.json", "items", "bad-name", cols); err == nil || !strings.Contains(err.Error(), "invalid field name") {
		t.Fatalf("invalid name = %v, want an identifier error", err)
	}
	cols["raw_payload"] = true
	if err := validateSeedColumn("ops/items.json", "items", "extra", cols); err == nil || !strings.Contains(err.Error(), "not a column") {
		t.Fatalf("unknown field with payload = %v, want a mapping error", err)
	}
}

func TestHasTenantDemoSeedUser(t *testing.T) {
	if hasTenantDemoSeedUser([]map[string]any{{"seed_role": "admin"}}) {
		t.Fatal("no demo user")
	}
	if !hasTenantDemoSeedUser([]map[string]any{{"seed_role": "tenant_demo"}}) {
		t.Fatal("expected demo user")
	}
}

func TestMapRawUserToModel_DevDefaults(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("SEED_PROFILE", "development")
	u, err := mapRawUserToModel(map[string]any{
		"id":       "u1",
		"email":    "Test@Example.com",
		"name":     "User",
		"password": "LocalDev!Pass#2026",
	}, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "test@example.com" || u.Status != "active" {
		t.Fatalf("got %+v", u)
	}
	if u.PasswordHash == "" {
		t.Fatal("expected password hash")
	}
}

func TestMapRawUserToModel_RequiresPassword(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	_, err := mapRawUserToModel(map[string]any{
		"id":    "u1",
		"email": "a@b.com",
		"name":  "User",
	}, "", "", false)
	if err == nil {
		t.Fatal("expected missing password to fail")
	}
}

func TestSeedDryRunDataRoot(t *testing.T) {
	if got := seedDryRunDataRoot("/data/dev/users.json", "", "/repo", func(string) bool { return false }); got != "/data/dev" {
		t.Fatalf("profile dir = %s", got)
	}
	if got := seedDryRunDataRoot("", "/env/seed", "/repo", func(string) bool { return true }); got != "/env/seed" {
		t.Fatalf("env dir = %s", got)
	}
	got := seedDryRunDataRoot("", "", "/repo", func(dir string) bool {
		return dir == "/repo/backend/db/seed/data"
	})
	if got != "/repo/backend/db/seed/data" {
		t.Fatalf("fallback = %s", got)
	}
}
