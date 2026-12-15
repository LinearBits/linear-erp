package spec

import (
	"context"
	"testing"
)

func TestSpecificationComposition(t *testing.T) {
	ctx := context.Background()
	positive := Fn[int](func(_ context.Context, n int) bool { return n > 0 })
	even := Fn[int](func(_ context.Context, n int) bool { return n%2 == 0 })

	if !positive.And(even).IsSatisfiedBy(ctx, 2) {
		t.Fatal("positive AND even should match 2")
	}
	if positive.And(even).IsSatisfiedBy(ctx, 3) {
		t.Fatal("positive AND even should reject 3")
	}
	if !positive.Or(even).IsSatisfiedBy(ctx, -2) {
		t.Fatal("positive OR even should match -2")
	}
	if positive.Not().IsSatisfiedBy(ctx, 1) {
		t.Fatal("NOT positive should reject 1")
	}
}

func TestMapScopeSpecifications(t *testing.T) {
	ctx := context.Background()
	row := map[string]any{"tenant_id": "tenant-1", "company_id": "company-1", "status": "Active"}

	if !TenantScope[map[string]any]("tenant-1").IsSatisfiedBy(ctx, row) {
		t.Fatal("tenant scope should match same tenant")
	}
	if TenantScope[map[string]any]("tenant-2").IsSatisfiedBy(ctx, row) {
		t.Fatal("tenant scope should reject different tenant")
	}
	if !CompanyScope[map[string]any]("company-1").IsSatisfiedBy(ctx, row) {
		t.Fatal("company scope should match same company")
	}
	if CompanyScope[map[string]any]("company-2").IsSatisfiedBy(ctx, row) {
		t.Fatal("company scope should reject different company")
	}
}

func TestFilterEntityRows(t *testing.T) {
	rows := []map[string]any{
		{"id": "same", "tenant_id": "tenant-1", "company_id": "company-1"},
		{"id": "global-company", "tenant_id": "tenant-1"},
		{"id": "global-tenant", "company_id": "company-1"},
		{"id": "other-tenant", "tenant_id": "tenant-2", "company_id": "company-1"},
		{"id": "other-company", "tenant_id": "tenant-1", "company_id": "company-2"},
	}

	filtered := FilterEntityRows(context.Background(), rows, "tenant-1", "company-1")
	if len(filtered) != 3 {
		t.Fatalf("filtered rows = %d, want 3: %#v", len(filtered), filtered)
	}
	got := map[string]bool{}
	for _, row := range filtered {
		got[row["id"].(string)] = true
	}
	for _, id := range []string{"same", "global-company", "global-tenant"} {
		if !got[id] {
			t.Fatalf("filtered rows missing %q: %#v", id, filtered)
		}
	}
}
