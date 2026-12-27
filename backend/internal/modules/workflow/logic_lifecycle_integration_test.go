//go:build integration

package workflow

import (
	"context"
	"strings"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/features"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const (
	logicIntTenantID   = testutil.LogicIntTenantUUID
	logicIntCompanyID  = "logic-int-company"
	logicIntUserID     = "d1000001-0001-4001-8001-000000000001"
	logicIntApproverID = "d1000001-0001-4001-8001-000000000002"
	logicIntLogicKey   = "pricing.resolve"
)

func ensureLogicIntegrationFixtures(ctx context.Context, t *testing.T, db *pgxpool.Pool) {
	t.Helper()

	entitypolicy.Register("product", entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
		SoftDeletable: true,
		Archivable:    true,
	})
	entityregistry.Register(entityregistry.EntityDefinition{
		Name:      "product",
		TableName: "products",
	})
	entitypolicy.Register("productvariant", entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
		SoftDeletable: true,
		Archivable:    true,
	})
	entityregistry.Register(entityregistry.EntityDefinition{
		Name:      "productvariant",
		TableName: "product_variants",
	})

	if _, err := db.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING`,
		logicIntTenantID, "Logic Integration Tenant"); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, $3, 'USD') ON CONFLICT (id) DO NOTHING`,
		logicIntCompanyID, logicIntTenantID, "Logic Integration Company"); err != nil {
		t.Fatalf("insert company: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash)
		VALUES ($2, $1, 'logic-int-user@example.invalid', 'integration-only'),
		       ($3, $1, 'logic-int-approver@example.invalid', 'integration-only')
		ON CONFLICT (id) DO NOTHING`, logicIntTenantID, logicIntUserID, logicIntApproverID); err != nil {
		t.Fatalf("insert revision actors: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, price) VALUES ($1, $2, $3, $4, $5) ON CONFLICT (id) DO NOTHING`,
		"demo", logicIntTenantID, logicIntCompanyID, "Demo Product", 10.0); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO product_variants (id, product_id, tenant_id, company_id, name, price) VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (id) DO NOTHING`,
		"var-red", "demo", logicIntTenantID, logicIntCompanyID, "Red Variant", 10.0); err != nil {
		t.Fatalf("insert product variant: %v", err)
	}
}

func cleanupLogicIntegrationWorkflow(ctx context.Context, t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	_, _ = db.Exec(ctx, `UPDATE decision_tables SET published_revision_id = NULL, deleted_at = NOW()
		WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3`,
		logicIntTenantID, logicIntCompanyID, logicIntLogicKey)
	_, _ = db.Exec(ctx, `UPDATE workflows SET published_revision_id = NULL, deleted_at = NOW()
		WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3 AND kind = 'logic'`,
		logicIntTenantID, logicIntCompanyID, logicIntLogicKey)
	_, _ = db.Exec(ctx, `DELETE FROM code_revisions
		WHERE tenant_id = $1 AND company_id = $2 AND resource_type = 'logic' AND resource_id = $3`,
		logicIntTenantID, logicIntCompanyID, logicIntLogicKey)
}

func withLogicIntegrationScope(ctx context.Context) context.Context {
	return tenant.WithScope(ctx, tenant.Scope{
		TenantID:  logicIntTenantID,
		CompanyID: logicIntCompanyID,
		UserID:    logicIntUserID,
		Role:      "tenant_admin",
	})
}

type logicIntegrationPricingPort struct {
	db *pgxpool.Pool
}

func (p logicIntegrationPricingPort) GetProductBase(ctx context.Context, productID string) (float64, map[string]any, float64, error) {
	var price float64
	err := p.db.QueryRow(ctx, `SELECT price FROM products WHERE id = $1`, productID).Scan(&price)
	if err != nil {
		return 0, nil, 0, err
	}
	return price, map[string]any{"id": productID, "price": price}, 0, nil
}

func (p logicIntegrationPricingPort) ResolveVariantCatalogPrice(ctx context.Context, product map[string]any, variantID string) (float64, error) {
	if strings.TrimSpace(variantID) == "" {
		if product != nil {
			if price, ok := product["price"].(float64); ok && price > 0 {
				return price, nil
			}
		}
		price, _, _, err := p.GetProductBase(ctx, "demo")
		if err != nil {
			return 0, err
		}
		return price, nil
	}
	var price float64
	err := p.db.QueryRow(ctx, `SELECT price FROM product_variants WHERE id = $1`, variantID).Scan(&price)
	return price, err
}

func (logicIntegrationPricingPort) ApplyPriceList(_ context.Context, _, _, _ string, basePrice float64) (float64, string, bool, error) {
	return basePrice, "base_price", false, nil
}

func (logicIntegrationPricingPort) ApplyPriceListWithContext(_ context.Context, _ map[string]any, basePrice float64) (float64, string, bool, error) {
	return basePrice, "base_price", false, nil
}

func (logicIntegrationPricingPort) ApplyQuantityBreak(_ context.Context, _ string, quantity, currentPrice float64) (float64, bool, error) {
	if quantity >= 100 {
		return 8.5, true, nil
	}
	if quantity >= 10 {
		return currentPrice * 0.9, true, nil
	}
	return currentPrice, false, nil
}

func (logicIntegrationPricingPort) ApplyCustomerDiscount(_ context.Context, _ map[string]any, currentPrice float64) (float64, string, bool, error) {
	return currentPrice, "", false, nil
}

func TestLogicLifecycle_PublishAndRevert(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ctx = withLogicIntegrationScope(ctx)

	db := testutil.OpenIntegrationPool(t, ctx)

	ensureLogicIntegrationFixtures(ctx, t, db)
	cleanupLogicIntegrationWorkflow(ctx, t, db)
	t.Cleanup(func() { cleanupLogicIntegrationWorkflow(context.Background(), t, db) })

	entityRepo := repository.NewPostgresEntityRepository(db)
	repo := NewRepository(db)
	pricingPort := logicIntegrationPricingPort{db: db}
	svc := NewService(ServiceDeps{Repo: repo, CRUD: crud.NewCRUDPort(entityRepo), Flags: features.NewService(entityRepo), Pricing: pricingPort, TxMgr: testutil.NoOpTxManager{}})
	if err := svc.EnsurePlatformLogicTemplates(ctx); err != nil {
		t.Fatal(err)
	}
	registerLogicRunner(svc)
	t.Cleanup(func() { runner.Register(nil) })

	g, ok := platformDefaultGraph(logicIntLogicKey)
	if !ok {
		t.Fatal("missing platform graph")
	}

	bundle, err := svc.GetLogicBundle(ctx, logicIntLogicKey)
	if err != nil {
		t.Fatalf("get bundle: %v", err)
	}
	if bundle.Source != logicSourcePlatform {
		t.Fatalf("expected platform default before override, got %q", bundle.Source)
	}

	if bundle.PublishedRevisionID != "" {
		t.Fatalf("expected no company revision before override, got %q", bundle.PublishedRevisionID)
	}

	noDraft := ""
	_, err = svc.UpsertLogicGraph(ctx, logicIntLogicKey, workflowbundle.UpsertGraphRequest{Graph: *g, Version: &noDraft})
	if err != nil {
		t.Fatalf("upsert graph: %v", err)
	}
	if _, err := svc.UpsertLogicGraph(ctx, logicIntLogicKey, workflowbundle.UpsertGraphRequest{Graph: *g, Version: &noDraft}); !apperr.IsConflict(err) {
		t.Fatalf("a second save based on 'no draft' must conflict, got %v", err)
	}

	bundle, err = svc.GetLogicBundle(ctx, logicIntLogicKey)
	if err != nil {
		t.Fatalf("get bundle after upsert: %v", err)
	}
	if bundle.Source != wftypes.LogicSourceCompany {
		t.Fatalf("expected company override after upsert, got %q", bundle.Source)
	}
	if bundle.GraphVersion == "" || !bundle.HasUnpublishedChanges {
		t.Fatalf("a never-published draft has a graph version and unpublished changes, got %+v", bundle)
	}

	rev, err := svc.SubmitLogicForApproval(ctx, logicIntLogicKey, "integration test publish")
	if err != nil {
		t.Fatalf("submit for approval: %v", err)
	}
	approverCtx := tenant.WithScope(ctx, tenant.Scope{
		TenantID:  logicIntTenantID,
		CompanyID: logicIntCompanyID,
		UserID:    logicIntApproverID,
		Role:      "tenant_admin",
	})
	_, err = svc.ApproveLogicRevision(approverCtx, logicIntLogicKey, rev.ID)
	if err != nil {
		t.Fatalf("approve revision: %v", err)
	}

	bundle, err = svc.GetLogicBundle(ctx, logicIntLogicKey)
	if err != nil {
		t.Fatalf("get bundle after publish: %v", err)
	}
	if bundle.PublishedRevisionID != rev.ID || bundle.HasUnpublishedChanges || bundle.Status != "published" {
		t.Fatalf("expected the draft to be the live revision after approval, got %+v", bundle)
	}

	// A draft edit does not reach production: it runs the published snapshot.
	edited := *g
	edited.Nodes = append([]wftypes.Node(nil), g.Nodes...)
	edited.Nodes = append(edited.Nodes, wftypes.Node{ID: "note", Type: "cel-expression", Metadata: map[string]string{"expression": "1 == 1"}})
	if _, err := svc.UpsertLogicGraph(ctx, logicIntLogicKey, workflowbundle.UpsertGraphRequest{Graph: edited, Version: &bundle.GraphVersion}); err != nil {
		t.Fatalf("edit draft: %v", err)
	}
	live, ok, err := svc.publishedLogicSource(ctx, logicIntLogicKey)
	if err != nil || !ok || live.RevisionID != rev.ID || len(live.Graph.Nodes) != len(g.Nodes) {
		t.Fatalf("production must keep the published graph: ok=%v err=%v source=%+v", ok, err, live)
	}

	if err := svc.ResetCompanyLogicToInherited(ctx, logicIntLogicKey); err != nil {
		t.Fatalf("reset to inherited: %v", err)
	}
	bundle, err = svc.GetLogicBundle(ctx, logicIntLogicKey)
	if err != nil {
		t.Fatalf("get bundle after the reset: %v", err)
	}
	if bundle.Source != logicSourcePlatform {
		t.Fatalf("expected platform default after the reset, got %q", bundle.Source)
	}
	live, ok, err = svc.publishedLogicSource(ctx, logicIntLogicKey)
	if err != nil || !ok || live.RevisionID != "" {
		t.Fatalf("after a revert production follows the inherited template: ok=%v err=%v source=%+v", ok, err, live)
	}
}
