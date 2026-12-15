//go:build integration

package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	knowledgeservice "github.com/LinearBits/linear-erp/internal/modules/knowledge/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// Against the entity store: a viewer's list, page, search and get of
// documents return only the published public article.
func TestDocumentReaderFilterOnTheEntityStore(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := testutil.FlowTestTenantUUID, "it-knowledge-read-"+uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Flow Integration Tenant", "Knowledge read IT")
	marker := "reader-" + uuid.NewString()
	ids := map[string]string{}
	for _, row := range []struct {
		key, status string
		public      bool
	}{{"public", "published", true}, {"private", "published", false}, {"draft", "draft", true}} {
		id := uuid.NewString()
		ids[row.key] = id
		if _, err := pool.Exec(ctx, `INSERT INTO documents (id, tenant_id, company_id, title, status, approval_status, is_public)
			VALUES ($1, $2, $3, $4, $5, 'approved', $6)`, id, tenantID, companyID, marker+" "+row.key, row.status, row.public); err != nil {
			t.Fatalf("seed %s: %v", row.key, err)
		}
	}
	t.Cleanup(func() {
		bg := context.Background()
		for _, stmt := range []string{
			`DELETE FROM documents WHERE company_id = $1`,
			`DELETE FROM tax_zones WHERE company_id = $1`,
			`DELETE FROM companies WHERE id = $1`,
		} {
			if _, err := pool.Exec(bg, stmt, companyID); err != nil {
				t.Logf("cleanup %q: %v", stmt, err)
			}
		}
	})

	deps := depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     crud.NewCRUDPort(repository.NewPostgresEntityRepository(pool)),
		Registry: pluginkit.NewServiceRegistry(), TxMgr: typedrepo.NewTxManager(pool), DB: pool,
	})
	pluginkit.RegisterCapability(deps.Registry, pluginkit.AuthorizationCapability, authztest.RealAuthorizationPort())
	docs := knowledgeservice.NewDocumentReadService(deps)
	viewer := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-viewer", Role: "viewer"})

	rows, _, err := docs.List(viewer, map[string]any{}, 50, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(rows) != 1 || rows[0]["id"] != ids["public"] {
		t.Fatalf("viewer listed %d rows: %v", len(rows), rows)
	}
	page, err := docs.QueryPage(viewer, plugincaps.QueryPageParams{Query: marker, Limit: 50, IncludeTotal: true})
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0]["id"] != ids["public"] {
		t.Fatalf("viewer page: %v", page.Items)
	}
	found, _, err := docs.SearchPage(viewer, marker, 50, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(found) != 1 || found[0]["id"] != ids["public"] {
		t.Fatalf("viewer search: %v", found)
	}
	for _, key := range []string{"private", "draft"} {
		if _, err := docs.Get(viewer, ids[key]); err == nil {
			t.Fatalf("viewer read the %s article", key)
		}
	}
}
