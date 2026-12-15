//go:build integration

package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/industrypacks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The industry packs' workflows and rules install once in a company: a
// workflow from its built-in template, switched off, and a rule as a draft.
// A second apply finds both; a rule the company wrote itself is left alone.
func TestInstallPackBundles_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	ensureLogicIntegrationFixtures(ctx, t, db)
	companyID := "pack-int-" + uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Pack Integration Company', 'EGP')`,
		companyID, logicIntTenantID); err != nil {
		t.Fatalf("insert company: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"decision_tables", "workflows"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1 AND company_id = $2`, logicIntTenantID, companyID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: logicIntTenantID, CompanyID: companyID, UserID: "pack-int-user", Role: "tenant_admin"})
	entityRepo := repository.NewPostgresEntityRepository(db)
	svc := NewService(ServiceDeps{Repo: NewRepository(db), CRUD: crud.NewCRUDPort(entityRepo), Flags: features.NewService(entityRepo), TxMgr: testutil.NoOpTxManager{}})
	if err := svc.EnsurePlatformLogicTemplates(ctx); err != nil {
		t.Fatalf("ensure the platform rules: %v", err)
	}

	install := func(b industrypacks.Bundle) industrypacks.Outcome {
		t.Helper()
		var out industrypacks.Outcome
		var err error
		if b.Kind == industrypacks.KindWorkflow {
			out, err = svc.installPackWorkflow(ctx, b.Template, "en")
		} else {
			out, err = svc.installPackLogic(ctx, b.LogicKey, b.Template)
		}
		if err != nil {
			t.Fatalf("install %s: %v", b.ID, err)
		}
		return out
	}
	var installed []industrypacks.Bundle
	for _, b := range industrypacks.All().Bundles {
		if b.Kind == industrypacks.KindWorkflow || b.Kind == industrypacks.KindLogic {
			installed = append(installed, b)
			if got := install(b); got.Status != industrypacks.StatusApplied {
				t.Fatalf("first install of %s = %+v", b.ID, got)
			}
		}
	}
	for _, b := range installed {
		if got := install(b); got.Status != industrypacks.StatusAlreadyPresent {
			t.Fatalf("second install of %s = %+v", b.ID, got)
		}
	}
	var workflows, enabled int
	if err := db.QueryRow(ctx, `SELECT COUNT(*), COUNT(*) FILTER (WHERE enabled) FROM workflows
		WHERE tenant_id = $1 AND company_id = $2 AND kind = 'automation' AND deleted_at IS NULL`,
		logicIntTenantID, companyID).Scan(&workflows, &enabled); err != nil {
		t.Fatal(err)
	}
	wantWorkflows := 0
	for _, b := range installed {
		if b.Kind == industrypacks.KindWorkflow {
			wantWorkflows++
		}
	}
	if workflows != wantWorkflows || enabled != 0 {
		t.Fatalf("workflows = %d (%d enabled), want %d switched off", workflows, enabled, wantWorkflows)
	}

	// A company that edits a rule the pack installed owns that rule from then on.
	var rule industrypacks.Bundle
	for _, b := range installed {
		if b.Kind == industrypacks.KindLogic {
			rule = b
			break
		}
	}
	if _, err := db.Exec(ctx, `UPDATE decision_tables SET content = jsonb_set(content::jsonb, '{edited}', 'true')
		WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3 AND deleted_at IS NULL`,
		logicIntTenantID, companyID, rule.LogicKey); err != nil {
		t.Fatal(err)
	}
	if got := install(rule); got.Status != industrypacks.StatusSkipped || got.Reason == "" {
		t.Fatalf("install over the company's own %s rule = %+v", rule.LogicKey, got)
	}
}
