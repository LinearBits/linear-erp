//go:build integration

package workflow

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const (
	logicApplyIntCompanyID = "logic-apply-int-company"
	logicApplyIntLogicKey  = "pos.session.close"
)

func cleanupLogicApplyIntegration(ctx context.Context, db *pgxpool.Pool) {
	_, _ = db.Exec(ctx, `UPDATE decision_tables SET deleted_at = NOW()
		WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3 AND deleted_at IS NULL`,
		logicIntTenantID, logicApplyIntCompanyID, logicApplyIntLogicKey)
	_, _ = db.Exec(ctx, `UPDATE workflows SET deleted_at = NOW()
		WHERE tenant_id = $1 AND company_id = $2 AND logic_key = $3 AND kind = 'logic' AND deleted_at IS NULL`,
		logicIntTenantID, logicApplyIntCompanyID, logicApplyIntLogicKey)
}

// decisionNodeTables returns the table id each decision-table node of the
// bundle names, by node id.
func decisionNodeTables(bundle *workflowbundle.Bundle) map[string]string {
	out := map[string]string{}
	for _, node := range bundle.Graph.Nodes {
		if node.Type == "decision-table" {
			out[node.ID] = node.Metadata["tableId"]
		}
	}
	return out
}

// A company rule names its decision table by id from the first edit on. An
// export of it (a saved and a marketplace template are the same document)
// carries that id, and the company that imports it stores the table under an
// id of its own: the imported node has to follow the table. And a template
// that cannot be stored whole must leave the draft as it was.
func TestImportLogicBundle_KeepsNodesOnTheirTables_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	ensureLogicIntegrationFixtures(ctx, t, db)
	if _, err := db.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, $3, 'USD') ON CONFLICT (id) DO NOTHING`,
		logicApplyIntCompanyID, logicIntTenantID, "Logic Apply Integration Company"); err != nil {
		t.Fatalf("insert company: %v", err)
	}
	cleanupLogicApplyIntegration(ctx, db)
	t.Cleanup(func() { cleanupLogicApplyIntegration(context.Background(), db) })
	ctx = tenant.WithScope(ctx, tenant.Scope{
		TenantID: logicIntTenantID, CompanyID: logicApplyIntCompanyID, UserID: "logic-int-user", Role: "tenant_admin",
	})

	entityRepo := repository.NewPostgresEntityRepository(db)
	svc := NewService(ServiceDeps{Repo: NewRepository(db), CRUD: crud.NewCRUDPort(entityRepo), Flags: features.NewService(entityRepo), TxMgr: testutil.NoOpTxManager{}})

	// The platform rows a company copies from are written at boot.
	if err := svc.EnsurePlatformLogicTemplates(ctx); err != nil {
		t.Fatalf("ensure the platform rules: %v", err)
	}
	// What the first table edit does: the company gets its own copy.
	if err := svc.EnsureCompanyLogicOverride(ctx, logicApplyIntLogicKey); err != nil {
		t.Fatalf("copy the rule for the company: %v", err)
	}
	export, err := svc.ExportLogicBundle(ctx, logicApplyIntLogicKey)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if len(export.Tables) != 1 {
		t.Fatalf("the export must carry the rule's table, got %d", len(export.Tables))
	}
	exported := decisionNodeTables(&workflowbundle.Bundle{Graph: export.Graph})
	if len(exported) == 0 {
		t.Fatal("the exported graph has no decision-table node")
	}
	for nodeID, tableID := range exported {
		if tableID != export.Tables[0].ID {
			t.Fatalf("node %q of the export names %q, want the exported table %q", nodeID, tableID, export.Tables[0].ID)
		}
	}

	if err := svc.ResetCompanyLogicToInherited(ctx, logicApplyIntLogicKey); err != nil {
		t.Fatalf("reset: %v", err)
	}
	imported, err := svc.ImportLogicBundle(ctx, logicApplyIntLogicKey, *export)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if len(imported.Tables) != 1 || imported.Tables[0].ID == export.Tables[0].ID {
		t.Fatalf("the import must store the one table under an id of this company, got %d table(s)", len(imported.Tables))
	}
	for nodeID, tableID := range decisionNodeTables(imported) {
		if tableID != imported.Tables[0].ID {
			t.Errorf("node %q names table %q after the import, want the imported table %q", nodeID, tableID, imported.Tables[0].ID)
		}
	}
	if err := validateLogicGraph(logicApplyIntLogicKey, imported); err != nil {
		t.Errorf("the imported rule must be publishable: %v", err)
	}

	broken := *export
	broken.Tables = []workflowbundle.RevisionTable{
		{ID: export.Tables[0].ID, Name: "Renamed by a broken import", Content: export.Tables[0].Content},
		{ID: "second", Name: "Not a decision document", Content: json.RawMessage(`{"nodes":"not a list"}`)},
	}
	if _, err := svc.ImportLogicBundle(ctx, logicApplyIntLogicKey, broken); err == nil {
		t.Fatal("an import with a table the engine cannot load must be refused")
	}
	after, err := svc.GetLogicBundle(ctx, logicApplyIntLogicKey)
	if err != nil {
		t.Fatalf("bundle after the refused import: %v", err)
	}
	if len(after.Tables) != 1 {
		t.Fatalf("a refused import must leave the rule its one table, got %d", len(after.Tables))
	}
	if after.Tables[0].Name != imported.Tables[0].Name || after.GraphVersion != imported.GraphVersion {
		t.Errorf("a refused import must leave the draft as it was: table named %q (was %q), graph version %q (was %q)",
			after.Tables[0].Name, imported.Tables[0].Name, after.GraphVersion, imported.GraphVersion)
	}
}
