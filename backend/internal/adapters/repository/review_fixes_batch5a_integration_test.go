//go:build integration

package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	entityrepo "github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestBatch5ARepositoryFixes_Integration(t *testing.T) {
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	bypass := tenant.BypassContext(ctx)

	tenantA, companyA := uuid.NewString(), "co-"+uuid.NewString()
	tenantB, companyB := uuid.NewString(), "co-"+uuid.NewString()
	companyA2 := "co-" + uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantA, companyA, "Batch5A A", "Co A1")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantA, companyA2, "Batch5A A", "Co A2")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantB, companyB, "Batch5A B", "Co B1")
	t.Cleanup(func() {
		_, _ = pool.Exec(tenant.BypassContext(context.Background()), `DELETE FROM purchase_orders WHERE tenant_id = ANY($1::uuid[])`, []string{tenantA, tenantB})
	})

	p1, p2, p3, pOtherCo, pOtherTenant := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, row := range []struct {
		id, tid, cid, num string
	}{
		{p1, tenantA, companyA, "PO-C"},
		{p2, tenantA, companyA, "PO-A"},
		{p3, tenantA, companyA, "PO-B"},
		{pOtherCo, tenantA, companyA2, "PO-OC"},
		{pOtherTenant, tenantB, companyB, "PO-OT"},
	} {
		if _, err := pool.Exec(bypass, `
			INSERT INTO purchase_orders (id, tenant_id, company_id, order_number, status, raw_payload)
			VALUES ($1, $2::uuid, $3, $4, 'draft', '{"is_rfq":true}'::jsonb)`,
			row.id, row.tid, row.cid, row.num,
		); err != nil {
			t.Fatalf("insert purchase_order %s: %v", row.num, err)
		}
	}

	entities := entityregistry.NewRegistry()
	orig := entityregistry.DefaultRegistry()
	entityregistry.SetDefaultRegistryForTest(entities)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(orig) })
	entities.Register(entityregistry.EntityDefinition{Name: "PurchaseOrder", TableName: "purchase_orders"})
	entitypolicy.Register("PurchaseOrder", entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
		SoftDeletable: true,
	})

	repo := entityrepo.NewPostgresEntityRepository(pool)
	ctxA := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantA, CompanyID: companyA, UserID: "u1"})

	// 1. Grouped QueryEntityPage sorted by order_number even when __fields omits order_number.
	page, err := repo.QueryEntityPage(ctxA, "PurchaseOrder", plugincaps.QueryPageParams{
		Filters:           map[string]any{"__fields": []string{"id", "status"}},
		Sort:              "order_number",
		GroupBy:           "status",
		GroupBuckets:      true,
		IncludeGroupItems: true,
		Limit:             10,
	})
	if err != nil {
		t.Fatalf("grouped QueryEntityPage with unprojected sort column failed: %v", err)
	}
	items := page.Groups["draft"]
	if len(items) != 3 || items[0]["id"] != p2 || items[1]["id"] != p3 || items[2]["id"] != p1 {
		t.Fatalf("expected items ordered by order_number (p2, p3, p1), got %+v", items)
	}

	// 2. BulkUpdateStatus enforces tenant + company isolation across multi-tenant rows.
	updated, err := repo.BulkUpdateStatus(ctxA, "PurchaseOrder", "submitted", []string{p1, pOtherCo, pOtherTenant}, time.Now())
	if err != nil {
		t.Fatalf("BulkUpdateStatus failed: %v", err)
	}
	if updated != 1 {
		t.Fatalf("expected only 1 same-tenant same-company row updated, got %d", updated)
	}

	// 3. $ine []any slice + raw_payload.* dot filter + ListWithCursor preserves caller filters for Count.
	filters := map[string]any{
		"status":             map[string]any{"$ine": []any{"submitted"}},
		"raw_payload.is_rfq": true,
		"__fields":           []string{"id", "order_number"},
	}
	cursorItems, _, _, err := repo.ListWithCursor(ctxA, "PurchaseOrder", filters, 10, "")
	if err != nil {
		t.Fatalf("ListWithCursor with dot filter & $ine []any failed: %v", err)
	}
	if len(cursorItems) != 2 {
		t.Fatalf("expected 2 non-submitted RFQ rows, got %d (%+v)", len(cursorItems), cursorItems)
	}
	total, err := repo.Count(ctxA, "PurchaseOrder", filters)
	if err != nil {
		t.Fatalf("Count after ListWithCursor failed: %v", err)
	}
	if total != 2 {
		t.Fatalf("expected Count == 2 reusing caller filters, got %d", total)
	}
}
