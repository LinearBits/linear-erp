//go:build integration

package workflow

import (
	"context"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const (
	threeTierTenantID  = "3fe04af4-c111-55e1-950d-90b8d9fd3534"
	threeTierCompanyID = "d555dc6c-1fc7-5e80-ac79-b12a803b12dd"
	threeTierLogicKey  = "promotions.stack_policy"
)

func openThreeTierIntegrationDB(t *testing.T) (*pgxpool.Pool, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	ctx = tenant.WithScope(ctx, tenant.Scope{
		TenantID:  threeTierTenantID,
		CompanyID: threeTierCompanyID,
		UserID:    "three-tier-test",
		Role:      "tenant_admin",
	})
	return testutil.OpenIntegrationPool(t, ctx), ctx
}

func TestThreeTier_ResolveRequiresPlatformTemplate(t *testing.T) {
	db, ctx := openThreeTierIntegrationDB(t)

	entityRepo := repository.NewPostgresEntityRepository(db)
	repo := NewRepository(db)
	svc := NewService(ServiceDeps{Repo: repo, CRUD: crud.NewCRUDPort(entityRepo), Flags: features.NewService(entityRepo), TxMgr: testutil.NoOpTxManager{}})

	const dbBackedKey = "loyalty.validate_redemption"
	restorePlatformLogicTemplate := func() {
		_, _ = db.Exec(context.Background(), `
			UPDATE platform_logic_templates
			SET deleted_at = NULL
			WHERE logic_key = $1 AND (variant_key IS NULL OR variant_key = '')
		`, dbBackedKey)
	}
	restorePlatformLogicTemplate()
	t.Cleanup(restorePlatformLogicTemplate)

	resolved, err := svc.ResolveLogicBundle(ctx, dbBackedKey)
	if err != nil {
		t.Skipf("platform template %q not in DB — run make seed PROFILE=development: %v", dbBackedKey, err)
	}
	if resolved.Provenance.Source != wftypes.TemplateScopePlatform {
		t.Fatalf("expected platform source, got %q", resolved.Provenance.Source)
	}
	if resolved.Provenance.PlatformTemplateID == "" {
		t.Fatal("expected platform template lineage")
	}

	_, err = db.Exec(ctx, `
		UPDATE platform_logic_templates
		SET deleted_at = NOW()
		WHERE logic_key = $1 AND (variant_key IS NULL OR variant_key = '')
	`, dbBackedKey)
	if err != nil {
		t.Fatalf("soft-delete platform template: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `
			UPDATE platform_logic_templates
			SET deleted_at = NULL
			WHERE logic_key = $1 AND (variant_key IS NULL OR variant_key = '')
		`, dbBackedKey)
	})

	_, err = svc.ResolveLogicBundle(ctx, dbBackedKey)
	if err != errNotFound {
		t.Fatalf("expected errNotFound without a platform template, got %v", err)
	}
}

func TestThreeTier_ResolvedTableJDMRequiresPlatformTemplate(t *testing.T) {
	db, ctx := openThreeTierIntegrationDB(t)

	entityRepo := repository.NewPostgresEntityRepository(db)
	repo := NewRepository(db)
	svc := NewService(ServiceDeps{Repo: repo, CRUD: crud.NewCRUDPort(entityRepo), Flags: features.NewService(entityRepo), TxMgr: testutil.NoOpTxManager{}})

	const dbBackedKey = "loyalty.validate_redemption"
	restorePlatformLogicTemplate := func() {
		_, _ = db.Exec(context.Background(), `
			UPDATE platform_logic_templates
			SET deleted_at = NULL
			WHERE logic_key = $1 AND (variant_key IS NULL OR variant_key = '')
		`, dbBackedKey)
		rulecache.Forget(ctx)
	}
	restorePlatformLogicTemplate()
	t.Cleanup(restorePlatformLogicTemplate)

	if _, err := svc.logic.ResolveSource(ctx, dbBackedKey, true); err != nil {
		t.Skipf("platform template %q not in DB — run make seed PROFILE=development: %v", dbBackedKey, err)
	}

	if _, err := db.Exec(ctx, `
		UPDATE platform_logic_templates
		SET deleted_at = NOW()
		WHERE logic_key = $1 AND (variant_key IS NULL OR variant_key = '')
	`, dbBackedKey); err != nil {
		t.Fatalf("soft-delete platform template: %v", err)
	}
	rulecache.Forget(ctx)

	if _, err := svc.logic.ResolveSource(ctx, dbBackedKey, true); !apperr.IsConflict(err) {
		t.Fatalf("without a platform template nothing is published for the rule, got %v", err)
	}
}

func TestThreeTier_ResolveAndExecuteLogic(t *testing.T) {
	db, ctx := openThreeTierIntegrationDB(t)
	ctx = withLogicIntegrationScope(ctx)
	ensureLogicIntegrationFixtures(ctx, t, db)

	entityRepo := repository.NewPostgresEntityRepository(db)
	repo := NewRepository(db)
	svc := NewService(ServiceDeps{Repo: repo, CRUD: crud.NewCRUDPort(entityRepo), Flags: features.NewService(entityRepo), TxMgr: testutil.NoOpTxManager{}})
	registerLogicRunner(svc)
	t.Cleanup(func() { runner.Register(nil) })

	if err := svc.EnsurePlatformLogicTemplates(ctx); err != nil {
		t.Fatalf("install platform rules: %v", err)
	}
	fork, err := svc.ForkPlatformLogicToTenant(ctx, threeTierLogicKey)
	if err != nil {
		t.Fatalf("fork promotion rule: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(ctx, `DELETE FROM tenant_logic_templates WHERE id = $1 AND tenant_id = $2`, fork.ID, logicIntTenantID); err != nil {
			t.Errorf("remove promotion rule: %v", err)
		}
	})

	resolved, err := svc.ResolveLogicBundle(ctx, threeTierLogicKey)
	if err != nil {
		t.Fatalf("resolve bundle: %v", err)
	}
	if resolved.Provenance.Source != wftypes.TemplateScopeTenant {
		t.Fatalf("expected tenant source, got %q", resolved.Provenance.Source)
	}

	resp, err := svc.ExecuteLogic(ctx, threeTierLogicKey, ExecuteLogicRequest{
		Input: map[string]any{
			"promo_count":        2,
			"has_exclusive":      true,
			"total_discount_pct": 10,
		},
	})
	if err != nil {
		t.Fatalf("execute logic: %v", err)
	}
	allowed, _ := resp.Output["allowed"].(bool)
	if allowed {
		t.Fatalf("tenant template should reject exclusive stack, got %+v", resp.Output)
	}
}

func TestThreeTier_ResolveWorkflowTemplate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ctx = withLogicIntegrationScope(ctx)
	db := testutil.OpenIntegrationPool(t, ctx)
	ensureLogicIntegrationFixtures(ctx, t, db)

	entityRepo := repository.NewPostgresEntityRepository(db)
	repo := NewRepository(db)
	svc := NewService(ServiceDeps{Repo: repo, CRUD: crud.NewCRUDPort(entityRepo), Flags: features.NewService(entityRepo), TxMgr: testutil.NoOpTxManager{}})

	// The test brings its own platform template and the tenant's fork of it.
	const templateKey = "three-tier-test-reorder"
	const platformID = "plt-wf-three-tier-test-reorder"
	graph := `{"nodes":[{"id":"1","type":"receive-erp-event","name":"stock.low","inputs":[{"name":"eventName","type":"string","value":"stock.low"}]},` +
		`{"id":"2","type":"erp-send-notification","name":"Notify","inputs":[{"name":"title","type":"string","value":"Notify"},{"name":"message","type":"string","value":"Stock is low"}]}],` +
		`"edges":[{"source":"1","target":"2"}]}`
	removeFixtures := func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM tenant_workflow_templates WHERE template_key = $1`, templateKey)
		_, _ = db.Exec(context.Background(), `DELETE FROM platform_workflow_templates WHERE id = $1`, platformID)
	}
	removeFixtures()
	t.Cleanup(removeFixtures)
	if _, err := db.Exec(ctx, `INSERT INTO platform_workflow_templates (id, template_key, name, trigger, category, data)
		VALUES ($1, $2, 'Reorder', 'stock.low', 'automation', $3::jsonb)`, platformID, templateKey, graph); err != nil {
		t.Fatalf("insert platform template: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO tenant_workflow_templates (id, tenant_id, template_key, name, trigger, category, data, source_platform_template_id)
		VALUES ('twt-three-tier-test-reorder', $1, $2, 'Reorder (tenant)', 'stock.low', 'automation', $3::jsonb, $4)`,
		logicIntTenantID, templateKey, graph, platformID); err != nil {
		t.Fatalf("insert tenant template: %v", err)
	}

	_, prov, err := svc.ResolveWorkflowTemplate(ctx, templateKey)
	if err != nil {
		t.Fatalf("resolve workflow template: %v", err)
	}
	if prov.Source != wftypes.TemplateScopeTenant {
		t.Fatalf("expected tenant workflow source, got %q", prov.Source)
	}
	if prov.PlatformTemplateID != platformID {
		t.Fatalf("expected platform lineage id, got %q", prov.PlatformTemplateID)
	}

	wf, err := svc.CreateWorkflowFromTemplate(ctx, templateKey, "DEV reorder test", false)
	if err != nil {
		t.Fatalf("create workflow from template: %v", err)
	}
	if wf.Name != "DEV reorder test" {
		t.Fatalf("unexpected workflow name %q", wf.Name)
	}
	if len(wf.Nodes) != 2 {
		t.Fatalf("expected 2 normalized nodes, got %d", len(wf.Nodes))
	}
	if wf.Nodes[0].Type != "receive-erp-event" {
		t.Fatalf("expected erp trigger node, got %q", wf.Nodes[0].Type)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(),
			`UPDATE workflows SET deleted_at = NOW() WHERE id = $1`, wf.ID)
	})
}
