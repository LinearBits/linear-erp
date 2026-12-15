package authcore_test

// Package auth_test contains RLS (Row Level Security) cross-tenant isolation
// tests. Full integration tests require a live PostgreSQL connection and are
// skipped in short/unit mode.
//
// To run integration tests locally:
//
//	make test-integration SUITE=rls
// Or: go test ./internal/platform/auth/... -run TestRLSTenantIsolation -v
//
// The tests verify that the tenant_isolation RLS policy used across all
// tenant-scoped tables returns zero rows when queried from a different tenant
// context (different app.tenant_id setting).

import (
	"strings"
	"testing"
)

// rlsTable describes a tenant-scoped table and the policy expression used to
// isolate it. Policy expressions are validated for correctness in unit mode;
// full isolation is verified in integration mode.
type rlsTable struct {
	name         string
	tenantColumn string
	policyExpr   string
}

// tenantScopedTables is the authoritative list of tenant-scoped tables that
// must have RLS enabled. Extend this list when new tenant-scoped tables are
// added via migrations.
var tenantScopedTables = []rlsTable{
	{name: "tax_entries", tenantColumn: "tenant_id",
		policyExpr: "tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid"},
	{name: "products", tenantColumn: "tenant_id",
		policyExpr: "tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid"},
	{name: "sales", tenantColumn: "tenant_id",
		policyExpr: "tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid"},
	{name: "customers", tenantColumn: "tenant_id",
		policyExpr: "tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid"},
	{name: "invoices", tenantColumn: "tenant_id",
		policyExpr: "tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid"},
	{name: "payments", tenantColumn: "tenant_id",
		policyExpr: "tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid"},
	{name: "companies", tenantColumn: "tenant_id",
		policyExpr: "tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid"},
	{name: "employees", tenantColumn: "tenant_id",
		policyExpr: "tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid"},
	{name: "registers", tenantColumn: "tenant_id",
		policyExpr: "tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid"},
	{name: "stock_levels", tenantColumn: "tenant_id",
		policyExpr: "tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid"},
}

// TestRLSPolicyFormats verifies that each entry in tenantScopedTables has a
// syntactically consistent policy expression. This runs in unit mode (no DB).
func TestRLSPolicyFormats(t *testing.T) {
	for _, tc := range tenantScopedTables {
		t.Run(tc.name, func(t *testing.T) {
			if strings.TrimSpace(tc.name) == "" {
				t.Error("table name must not be empty")
			}
			if strings.TrimSpace(tc.tenantColumn) == "" {
				t.Errorf("table %s: tenantColumn must not be empty", tc.name)
			}
			if strings.Contains(tc.policyExpr, "bypass_rls") {
				t.Errorf("table %s: only a BYPASSRLS role may read across tenants, never a session setting", tc.name)
			}
			if !strings.Contains(tc.policyExpr, "app.tenant_id") {
				t.Errorf("table %s: policy must include app.tenant_id check", tc.name)
			}
		})
	}
}

// TestRLSTenantIsolation_Integration is defined in rls_isolation_integration_test.go (integration build tag).
