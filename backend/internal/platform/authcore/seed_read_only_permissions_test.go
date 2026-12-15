package authcore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type seedRoleRow struct {
	RoleCode    string                     `json:"role_code"`
	Permissions map[string]map[string]bool `json:"permissions"`
}

func loadProductionSeedRoles(t *testing.T) []seedRoleRow {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	moduleRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	path := filepath.Join(moduleRoot, "db", "seed", "data", "production", "auth", "roles.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read seed roles: %v", err)
	}
	var rows []seedRoleRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("parse seed roles: %v", err)
	}
	return rows
}

func seedGrants(permissions map[string]map[string]bool, resource, action string) bool {
	if permissions == nil {
		return false
	}
	if star, ok := permissions["*"]; ok && (star["*"] || star[action]) {
		return true
	}
	if row, ok := permissions[resource]; ok && row[action] {
		return true
	}
	return false
}

// TestSeedReadOnlyHrNavWithoutEmployee ensures seeded read_only can open hr:view routes
// without an employees grant (Onboarding Hub parity with Go readOnlyRole).
func TestSeedReadOnlyHrNavWithoutEmployee(t *testing.T) {
	rows := loadProductionSeedRoles(t)
	var readOnly *seedRoleRow
	for i := range rows {
		if rows[i].RoleCode == "read_only" {
			readOnly = &rows[i]
			break
		}
	}
	if readOnly == nil {
		t.Fatal("read_only role missing from production seed roles.json")
	}
	if !seedGrants(readOnly.Permissions, "hr", "view") {
		t.Error("seed read_only should grant hr.view for onboarding routes")
	}
	if seedGrants(readOnly.Permissions, "employees", "view") {
		t.Error("seed read_only must not grant employees.view")
	}
}
