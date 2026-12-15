package authcore

import (
	"context"
	"strings"
	"testing"
)

type stubPolicyRows struct {
	next bool
}

func (r *stubPolicyRows) Next() bool {
	if r.next {
		r.next = false
		return true
	}
	return false
}

func (r *stubPolicyRows) Scan(_ ...any) error { return nil }
func (r *stubPolicyRows) Close() error        { return nil }
func (r *stubPolicyRows) Err() error          { return nil }

type capturingPolicyDB struct {
	lastQuery string
}

func (d *capturingPolicyDB) QueryContext(_ context.Context, query string, _ ...any) (Rows, error) {
	d.lastQuery = query
	return &stubPolicyRows{next: false}, nil
}

func TestLoadRolePolicy_SystemRoleQueryUsesBaseRoleTypeColumn(t *testing.T) {
	t.Parallel()

	db := &capturingPolicyDB{}
	loader := NewRolePolicyLoader(db)

	_, err := loader.LoadRolePolicy(context.Background(), "", "manager", "t1")
	if err != nil {
		t.Fatalf("LoadRolePolicy returned error: %v", err)
	}
	if !strings.Contains(db.lastQuery, "base_role_type = $2") {
		t.Fatalf("expected system-role query to filter on base_role_type, got: %s", db.lastQuery)
	}
	if strings.Contains(db.lastQuery, " role_type =") {
		t.Fatalf("system-role query must not reference roles.role_type, got: %s", db.lastQuery)
	}
	// A custom role shares base_role_type with its base: without this filter its
	// policy was applied to every holder of the plain system role.
	if !strings.Contains(db.lastQuery, "is_system_role = true") {
		t.Fatalf("system-role query must read system-role rows only, got: %s", db.lastQuery)
	}
	if strings.Contains(db.lastQuery, " is_system ") {
		t.Fatalf("system-role query must not reference legacy is_system column, got: %s", db.lastQuery)
	}
}

func TestLoadRolePolicy_DoesNotCacheEmptyResultWithoutTenant(t *testing.T) {
	t.Parallel()

	db := &capturingPolicyDB{}
	loader := NewRolePolicyLoader(db)

	policy, err := loader.LoadRolePolicy(context.Background(), "role-1", "", "")
	if err != nil {
		t.Fatalf("LoadRolePolicy: %v", err)
	}
	if policy == nil {
		t.Fatal("expected empty policy, got nil")
	}
	if len(loader.cache) != 0 {
		t.Fatalf("empty RLS miss must not be cached as no-policy, cache=%v", loader.cache)
	}
}
