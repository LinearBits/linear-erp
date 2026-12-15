//go:build integration

package workflow

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The platform template row is the operator's working copy: an edit waiting
// for approval is written there first. Installing a platform template (by its
// id or its variant key) used to copy that unapproved edit into the company's
// draft, where every other read of the template serves the approved revision.
func TestInstallPlatformLogicTemplateCopiesTheApprovedRevision_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)

	templateID, revisionID := uuid.NewString(), uuid.NewString()
	variantKey := "variant:review-" + templateID
	cleanup := func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM platform_logic_templates WHERE id = $1`, templateID)
		_, _ = db.Exec(context.Background(), `DELETE FROM code_revisions WHERE id = $1`, revisionID)
	}
	cleanup()
	t.Cleanup(cleanup)

	approved, err := json.Marshal(map[string]any{
		"logicKey": "sales.discount_approval", "variantKey": variantKey, "name": "Approved name",
		"tableContent": map[string]any{"marker": "approved"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO code_revisions (id, scope_level, resource_type, resource_id, revision_number, content, status)
		VALUES ($1, 'platform', $2, $3, 1, $4, 'published')`,
		revisionID, coderevision.ResourcePlatformLogicTemplate, templateID, approved); err != nil {
		t.Fatalf("insert the approved revision: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO platform_logic_templates (id, logic_key, variant_key, name, table_content, status)
		VALUES ($1, 'sales.discount_approval', $2, 'Unapproved name', '{"marker": "unapproved"}', 'published')`,
		templateID, variantKey); err != nil {
		t.Fatalf("insert the template row: %v", err)
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	svc := NewService(ServiceDeps{Repo: NewRepository(db), CRUD: crud.NewCRUDPort(entityRepo), Flags: features.NewService(entityRepo), TxMgr: testutil.NoOpTxManager{}})
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: logicIntTenantID, CompanyID: logicIntCompanyID, UserID: "logic-int-user", Role: "tenant_admin"})

	for _, id := range []string{"platform:" + templateID, variantKey} {
		bundle, err := svc.resolveLogicTemplateBundle(ctx, id)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if bundle.Title != "Approved name" || len(bundle.Tables) != 1 {
			t.Fatalf("%s: want the approved template, got title %q with %d tables", id, bundle.Title, len(bundle.Tables))
		}
		var content map[string]any
		if err := json.Unmarshal(bundle.Tables[0].Content, &content); err != nil || content["marker"] != "approved" {
			t.Fatalf("%s: want the approved table, got %s", id, bundle.Tables[0].Content)
		}
	}
}
