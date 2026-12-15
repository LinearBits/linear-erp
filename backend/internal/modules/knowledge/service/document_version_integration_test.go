//go:build integration

package service_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/knowledge"
	knowledgeservice "github.com/LinearBits/linear-erp/internal/modules/knowledge/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitywire"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func init() {
	entitywire.ManifestEntities([]pluginkit.Manifest{(&knowledge.Module{}).Manifest()})
}

// Concurrent saves of one document each count the stored versions before
// inserting; without a per-document lock two of them wrote the same number.
func TestConcurrentSavesNumberDistinctVersions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := testutil.FlowTestTenantUUID, "it-knowledge-"+uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Flow Integration Tenant", "Knowledge IT")
	t.Cleanup(func() {
		bg := context.Background()
		for _, stmt := range []string{
			`DELETE FROM document_versions WHERE company_id = $1`,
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
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-knowledge-user", Role: "manager"})

	doc, err := knowledgeservice.NewDocumentService(deps).Create(ctx, map[string]any{"title": "Opening hours"})
	if err != nil {
		t.Fatalf("create document: %v", err)
	}
	documentID := doc["id"].(string)
	versions := knowledgeservice.NewDocumentVersionService(deps)

	const saves = 8
	errs := make(chan error, saves)
	var wg sync.WaitGroup
	for range saves {
		wg.Go(func() {
			_, err := versions.Create(ctx, map[string]any{
				"document_id": documentID, "version_number": "1",
				"title": "Opening hours", "change_summary": "save",
			})
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("save version: %v", err)
		}
	}

	rows, err := pool.Query(ctx, `SELECT version_number::text FROM document_versions WHERE document_id = $1`, documentID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		got = append(got, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	got = slices.Compact(got)
	if len(got) != saves {
		t.Fatalf("%d concurrent saves produced %d distinct version numbers: %v", saves, len(got), got)
	}
}
