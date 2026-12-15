//go:build integration

package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestDeleteGuardSeesJSONDocumentLines(t *testing.T) {
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	tenantID, companyID := uuid.NewString(), "docguard-"+uuid.NewString()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	quoted, ordered, variantOnly, free := "q-"+companyID, "o-"+companyID, "vp-"+companyID, "f-"+companyID
	variantID := "v-" + companyID
	exec(`INSERT INTO tenants (id, name) VALUES ($1::uuid, 'Doc Guard')`, tenantID)
	exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2::uuid, 'Doc Guard', 'USD')`, companyID, tenantID)
	for _, id := range []string{quoted, ordered, variantOnly, free} {
		exec(`INSERT INTO products (id, tenant_id, company_id, name) VALUES ($1, $2::uuid, $3, $1)`, id, tenantID, companyID)
	}
	exec(`INSERT INTO product_variants (id, tenant_id, company_id, product_id, name, sku) VALUES ($1, $2::uuid, $3, $4, 'Red', 'RED-'||$3)`,
		variantID, tenantID, companyID, variantOnly)
	exec(`INSERT INTO quotations (id, tenant_id, company_id, status, items) VALUES ($1, $2::uuid, $3, 'draft',
		jsonb_build_array(jsonb_build_object('product_id', $4::text, 'quantity', 1)))`, "quote-"+companyID, tenantID, companyID, quoted)
	exec(`INSERT INTO sales_orders (id, tenant_id, company_id, status, items) VALUES ($1, $2::uuid, $3, 'pending',
		jsonb_build_array(jsonb_build_object('product_id', $4::text, 'quantity', 1),
			jsonb_build_object('product_id', $5::text, 'product_variant_id', $6::text, 'quantity', 2)))`,
		"order-"+companyID, tenantID, companyID, ordered, "other-"+companyID, variantID)

	ctx = tenant.WithScope(db.ContextWithTx(ctx, tx), tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{DB: pool})).(*DefaultService)
	for _, id := range []string{quoted, ordered} {
		if err := svc.refuseWhileOnDocuments(ctx, "product_id", id, "product"); !apperr.IsConflict(err) {
			t.Fatalf("product %s on a document: %v, want conflict", id, err)
		}
	}
	if err := svc.refuseWhileOnDocuments(ctx, "product_variant_id", variantID, "variant"); !apperr.IsConflict(err) {
		t.Fatalf("variant on a sales order line: %v, want conflict", err)
	}
	if err := svc.refuseWhileOnDocuments(ctx, "product_id", free, "product"); err != nil {
		t.Fatalf("a product on no document: %v", err)
	}
	if err := svc.refuseWhileOnDocuments(ctx, "product_id", variantOnly, "product"); err != nil {
		t.Fatalf("a product whose lines name only another product: %v", err)
	}
}
