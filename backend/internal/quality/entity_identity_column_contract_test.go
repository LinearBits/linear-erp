package quality

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil/schemasql"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func loadIdentitySchemaSQL(t *testing.T) string {
	t.Helper()
	return schemasql.SQL(t)
}

func identityTableColumns(t *testing.T, table string) map[string]struct{} {
	t.Helper()
	sql := loadIdentitySchemaSQL(t)
	var marker string
	start := -1
	for _, prefix := range []string{"erp.", "kernel.", "public.", ""} {
		candidate := "CREATE TABLE " + prefix + table + " (\n"
		if idx := strings.Index(sql, candidate); idx >= 0 {
			marker = candidate
			start = idx
			break
		}
	}
	if start < 0 {
		t.Fatalf("CREATE TABLE [kernel.|public.]%s not found in identity schema", table)
	}
	rest := sql[start+len(marker):]
	end := strings.Index(rest, "\n);")
	if end < 0 {
		t.Fatalf("end of CREATE TABLE public.%s not found", table)
	}

	cols := make(map[string]struct{})
	for _, line := range strings.Split(rest[:end], "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "CONSTRAINT") {
			continue
		}
		line = strings.TrimSuffix(line, ",")
		parts := strings.Fields(line)
		if len(parts) == 0 {
			continue
		}
		cols[strings.Trim(parts[0], `"`)] = struct{}{}
	}
	return cols
}

func assertFieldsNotOnTable(t *testing.T, table string, fields []string, source string) {
	t.Helper()
	cols := identityTableColumns(t, table)
	for _, field := range fields {
		if _, ok := cols[field]; ok {
			t.Errorf("%s references %q but public.%s has that legacy/extra column", source, field, table)
		}
	}
}

func assertFieldsOnTable(t *testing.T, table string, fields []string, source string) {
	t.Helper()
	cols := identityTableColumns(t, table)
	for _, field := range fields {
		if _, ok := cols[field]; !ok {
			t.Errorf("%s references %q but public.%s has no such column", source, field, table)
		}
	}
}

func assertFieldsNotInList(t *testing.T, fields []string, forbidden []string, source string) {
	t.Helper()
	for _, bad := range forbidden {
		for _, field := range fields {
			if field == bad {
				t.Errorf("%s must not include legacy column %q", source, bad)
			}
		}
	}
}

// Guardrail: auth Role/User plugin metadata must not reference columns dropped from identity schema
// (e.g. roles.role_type, users.role_type, roles.status).
func TestAuthEntityRestrictedFields_matchIdentitySchema(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}

	roleFields := entitypolicy.GetBehavior("Role").RestrictedFields
	userFields := entitypolicy.GetBehavior("User").RestrictedFields

	assertFieldsNotInList(t, roleFields, []string{"role_type", "status"}, "Role RestrictedFields")
	assertFieldsNotInList(t, userFields, []string{"role_type"}, "User RestrictedFields")

	assertFieldsOnTable(t, "roles", []string{"base_role_type", "is_active"}, "Role identity schema")
	assertFieldsNotOnTable(t, "roles", []string{"role_type", "status", "is_system"}, "roles table legacy columns")
	assertFieldsNotOnTable(t, "workspace_members", []string{"role_type"}, "workspace_members table legacy columns")
}
