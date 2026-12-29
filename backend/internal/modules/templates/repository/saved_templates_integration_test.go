package repository

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/templates/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSavedTemplateStore_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, tenant.BypassContext(ctx))
	bypass := tenant.BypassContext(ctx)

	var tenantA, tenantB string
	if err := pool.QueryRow(bypass, `INSERT INTO tenants (id, name) VALUES (gen_random_uuid(), 'Tpl Tenant A') RETURNING id::text`).Scan(&tenantA); err != nil {
		t.Fatalf("create tenant A: %v", err)
	}
	if err := pool.QueryRow(bypass, `INSERT INTO tenants (id, name) VALUES (gen_random_uuid(), 'Tpl Tenant B') RETURNING id::text`).Scan(&tenantB); err != nil {
		t.Fatalf("create tenant B: %v", err)
	}
	companyA := "co-tpl-a"
	companyB := "co-tpl-b"
	if _, err := pool.Exec(bypass, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Co A', 'USD'), ($3, $4::uuid, 'Co B', 'USD')`, companyA, tenantA, companyB, tenantB); err != nil {
		t.Fatalf("create companies: %v", err)
	}
	t.Cleanup(func() {
		c := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(c, `DELETE FROM saved_templates WHERE tenant_id IN ($1::uuid, $2::uuid)`, tenantA, tenantB)
		_, _ = pool.Exec(c, `DELETE FROM companies WHERE id IN ($1, $2)`, companyA, companyB)
		_, _ = pool.Exec(c, `DELETE FROM tenants WHERE id IN ($1::uuid, $2::uuid)`, tenantA, tenantB)
	})

	store := NewSavedTemplateStore(pool)
	user1 := tenant.Scope{TenantID: tenantA, CompanyID: companyA, UserID: "u1"}
	user2 := tenant.Scope{TenantID: tenantA, CompanyID: companyA, UserID: "u2"}
	otherTenant := tenant.Scope{TenantID: tenantB, CompanyID: companyB, UserID: "u3"}

	priv, err := store.Create(tenant.WithScope(ctx, user1), user1, "User One", types.SaveSavedTemplateRequest{
		SurfaceKey: "entity:Invoice",
		Title:      "Private Net 15",
		Payload:    map[string]any{"payment_terms": "net_15"},
		Visibility: types.SavedTemplatePrivate,
	})
	if err != nil {
		t.Fatalf("create private template: %v", err)
	}
	shared, err := store.Create(tenant.WithScope(ctx, user1), user1, "User One", types.SaveSavedTemplateRequest{
		SurfaceKey: "entity:Invoice",
		Title:      "Company Net 30",
		Payload:    map[string]any{"payment_terms": "net_30"},
		Visibility: types.SavedTemplateCompany,
	})
	if err != nil {
		t.Fatalf("create shared template: %v", err)
	}

	// Author sees both; peer sees only company-shared; other tenant sees none.
	u1List, err := store.List(tenant.WithScope(ctx, user1), user1, "entity:Invoice")
	if err != nil || len(u1List) != 2 {
		t.Fatalf("expected 2 templates for author, got %d (%v)", len(u1List), err)
	}
	u2List, err := store.List(tenant.WithScope(ctx, user2), user2, "entity:Invoice")
	if err != nil || len(u2List) != 1 || u2List[0].ID != shared.ID {
		t.Fatalf("expected only shared template for peer, got %+v (%v)", u2List, err)
	}
	bList, err := store.List(tenant.WithScope(ctx, otherTenant), otherTenant, "entity:Invoice")
	if err != nil || len(bList) != 0 {
		t.Fatalf("RLS leak across tenants: got %+v (%v)", bList, err)
	}

	// Optimistic version check.
	v1 := shared.Version
	updated, err := store.Update(tenant.WithScope(ctx, user1), user1, shared.ID, &v1, types.SaveSavedTemplateRequest{
		SurfaceKey: "entity:Invoice",
		Title:      "Company Net 45",
		Payload:    map[string]any{"payment_terms": "net_45"},
		Visibility: types.SavedTemplateCompany,
	})
	if err != nil || updated.Version != 2 {
		t.Fatalf("expected version 2 after update, got %+v (%v)", updated, err)
	}
	if _, err := store.Update(tenant.WithScope(ctx, user1), user1, shared.ID, &v1, types.SaveSavedTemplateRequest{
		SurfaceKey: "entity:Invoice",
		Title:      "Stale Write",
		Payload:    map[string]any{},
		Visibility: types.SavedTemplateCompany,
	}); apperr.HTTPStatus(err) != http.StatusPreconditionFailed {
		t.Fatalf("expected 412 precondition failed on stale version, got %v", err)
	}

	// FindBySurfaceAndTitle supports idempotent import.
	found, err := store.FindBySurfaceAndTitle(tenant.WithScope(ctx, user2), user2, "entity:Invoice", "company net 45", types.SavedTemplateCompany)
	if err != nil || found == nil || found.ID != shared.ID {
		t.Fatalf("expected case-insensitive lookup hit, got %+v (%v)", found, err)
	}

	// Soft delete removes from list.
	if err := store.SoftDelete(tenant.WithScope(ctx, user1), user1, priv.ID); err != nil {
		t.Fatalf("soft delete: %v", err)
	}
	after, err := store.List(tenant.WithScope(ctx, user1), user1, "entity:Invoice")
	if err != nil || len(after) != 1 {
		t.Fatalf("expected 1 template after soft delete, got %d (%v)", len(after), err)
	}
}
