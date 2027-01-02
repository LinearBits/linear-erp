//go:build integration

package service_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	templatesrepo "github.com/LinearBits/linear-erp/internal/modules/templates/repository"
	templateservice "github.com/LinearBits/linear-erp/internal/modules/templates/service"
	"github.com/LinearBits/linear-erp/internal/modules/templates/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestSavedTemplatesService_RejectsMissingOrDeletedUpdateIDAndResolvesAuthorName(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	bypass := tenant.BypassContext(ctx)
	pool := testutil.OpenIntegrationPool(t, bypass)

	var tenantID string
	if err := pool.QueryRow(bypass, `INSERT INTO tenants (id, name) VALUES (gen_random_uuid(), 'Tpl Svc Tenant') RETURNING id::text`).Scan(&tenantID); err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	companyID := "co-tpl-svc"
	if _, err := pool.Exec(bypass, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Co Svc', 'USD')`, companyID, tenantID); err != nil {
		t.Fatalf("create company: %v", err)
	}
	t.Cleanup(func() {
		c := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(c, `DELETE FROM saved_templates WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(c, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(c, `DELETE FROM tenants WHERE id = $1::uuid`, tenantID)
	})

	repo := testutil.NewMockEntityRepository()
	repo.Seed("User", map[string]any{"id": "u-author", "tenant_id": tenantID, "full_name": "Nadia Farid"})
	svc := templateservice.NewSavedTemplates(templatesrepo.NewSavedTemplateStore(pool), nil).WithUsers(crud.NewCRUDPort(repo))

	userCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u-author"})
	created, err := svc.SaveSavedTemplate(userCtx, types.SaveSavedTemplateRequest{
		SurfaceKey: "sales/invoices",
		Title:      "Net 30",
		Payload:    map[string]any{"terms": 30},
	})
	if err != nil {
		t.Fatalf("create template: %v", err)
	}
	if created.CreatedByName != "Nadia Farid" {
		t.Fatalf("CreatedByName = %q, want 'Nadia Farid' (not raw UUID)", created.CreatedByName)
	}

	if err := svc.DeleteSavedTemplate(userCtx, created.ID); err != nil {
		t.Fatalf("delete template: %v", err)
	}
	if _, err := svc.SaveSavedTemplate(userCtx, types.SaveSavedTemplateRequest{
		ID:         created.ID,
		SurfaceKey: "sales/invoices",
		Title:      "Resurrected",
		Payload:    map[string]any{"terms": 15},
	}); apperr.HTTPStatus(err) != http.StatusNotFound {
		t.Fatalf("saving deleted template id returned err = %v, want 404 Not Found", err)
	}

	custCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "u-author", CustomerID: "cust-1", Role: "customer"})
	if _, err := svc.ListSavedTemplates(custCtx, "sales/invoices"); !apperr.IsForbidden(err) {
		t.Fatalf("customer ListSavedTemplates = %v, want forbidden", err)
	}
}
