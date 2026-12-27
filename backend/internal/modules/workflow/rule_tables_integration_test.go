//go:build integration

package workflow

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// newRuleCompany is the workflow service and a company that never changed a rule.
func newRuleCompany(t *testing.T) (context.Context, *Service) {
	t.Helper()
	ctx := t.Context()
	db := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, userID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for _, insert := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO tenants (id, name) VALUES ($1, 'Rule tables')`, []any{tenantID}},
		{`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Shop', 'USD')`, []any{companyID, tenantID}},
		{`INSERT INTO workspace_members (id, tenant_id, email, password_hash) VALUES ($1, $2, $3, 'integration-only')`, []any{userID, tenantID, userID + "@example.invalid"}},
	} {
		if _, err := db.Exec(ctx, insert.sql, insert.args...); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.WithoutCancel(ctx), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	// The system module registers it in the app: a rule's switch is kept there.
	entityregistry.DefaultRegistry().Register(entityregistry.EntityDefinition{Name: "CompanySettings", TableName: "company_settings"})
	entitypolicy.Register("CompanySettings", entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})
	entities := repository.NewPostgresEntityRepository(db)
	svc := NewService(ServiceDeps{
		Repo: NewRepository(db), CRUD: crud.NewCRUDPort(entities), Flags: features.NewService(entities),
		Pricing: logicIntegrationPricingPort{db: db}, TxMgr: testutil.NoOpTxManager{},
	})
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: userID, Role: "tenant_admin"})
	if err := svc.EnsurePlatformLogicTemplates(ctx); err != nil {
		t.Fatal(err)
	}
	return ctx, svc
}

func rulesWithSteps() []string {
	var keys []string
	for _, entry := range workflowcatalog.LogicCatalog() {
		if catalogUsesGraph(entry.Key) {
			keys = append(keys, entry.Key)
		}
	}
	return keys
}

// inheritedTable is the table a rule runs before the company changes it, with a
// name nobody else uses.
func inheritedTable(t *testing.T, ctx context.Context, svc *Service, key, name string) decisiontable.UpsertDecisionTableRequest {
	t.Helper()
	bundle, err := svc.GetLogicBundle(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Tables) == 0 {
		t.Fatalf("%s runs no table", key)
	}
	return decisiontable.UpsertDecisionTableRequest{Name: name, Content: bundle.Tables[0].Content}
}

// liveTables are the tables the steps of the published rule read, by name.
func liveTables(t *testing.T, ctx context.Context, svc *Service, key string) []string {
	t.Helper()
	live, err := svc.logic.ResolveSource(ctx, key, true)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, node := range live.Graph.Nodes {
		if node.Type != "decision-table" {
			continue
		}
		for _, table := range live.Tables {
			if strings.HasSuffix(node.Metadata["tableId"], "/"+table.ID) {
				names = append(names, table.Name)
			}
		}
	}
	return names
}

func TestACompanysFirstTableIsTheOneItsRuleRuns(t *testing.T) {
	ctx, svc := newRuleCompany(t)
	keys := rulesWithSteps()
	if len(keys) == 0 {
		t.Fatal("no rule runs through steps")
	}
	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			created, err := svc.CreateDecisionTable(ctx, key, inheritedTable(t, ctx, svc, key, "Our own"))
			if err != nil {
				t.Fatal(err)
			}
			tables, err := svc.ListDecisionTables(ctx, key)
			if err != nil {
				t.Fatal(err)
			}
			if len(tables) != 1 || tables[0].ID != created.ID || tables[0].Name != "Our own" {
				t.Fatalf("the rule holds %+v", tables)
			}
			if _, err := svc.PublishLogic(ctx, key, "ours"); err != nil {
				t.Fatal(err)
			}
			if live := liveTables(t, ctx, svc, key); !slices.Equal(live, []string{"Our own"}) {
				t.Fatalf("the published rule reads %v", live)
			}
		})
	}
}

// A rule is tried to find out what it would change, so what was saved is tried
// and not what is live.
func TestARuleIsTriedAsItWasSaved(t *testing.T) {
	const key = "record.salesorder.create"
	ctx, svc := newRuleCompany(t)
	registerSaleRecords()
	svc.judge = rulehooks.New(rulehooks.Config{Fields: deskFields})
	refusing := func(message string) decisiontable.UpsertDecisionTableRequest {
		return decisiontable.UpsertDecisionTableRequest{Name: "House rule", Content: ruleTable(t,
			[]string{"cost"}, []string{"allowed", "message"}, []string{"> 100", "false", `"` + message + `"`})}
	}
	if _, _, err := svc.ruleToTry(ctx, key, TryRuleRequest{}); err == nil {
		t.Fatal("a rule nobody has written yet can be tried")
	}

	saved, err := svc.CreateDecisionTable(ctx, key, refusing("the live one"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PublishLogic(ctx, key, "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateDecisionTable(ctx, saved.ID, refusing("the saved one")); err != nil {
		t.Fatal(err)
	}
	table, name, err := svc.ruleToTry(ctx, key, TryRuleRequest{})
	if err != nil || name != "House rule" || !strings.Contains(string(table), "the saved one") {
		t.Fatalf("tried %q %s (%v), want the draft", name, table, err)
	}
	if _, _, err := svc.ruleToTry(tenant.WithScope(ctx, tenant.Scope{TenantID: uuid.NewString(), CompanyID: uuid.NewString()}), key, TryRuleRequest{}); err == nil {
		t.Fatal("another workspace tries this company's rule")
	}
}

func TestATableNoStepReadsIsNotPublished(t *testing.T) {
	const key = "approval.route"
	ctx, svc := newRuleCompany(t)
	used, err := svc.CreateDecisionTable(ctx, key, inheritedTable(t, ctx, svc, key, "Used"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateDecisionTable(ctx, key, inheritedTable(t, ctx, svc, key, "Beside it")); err != nil {
		t.Fatal(err)
	}
	report, err := svc.ValidateLogicBundle(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	if said := fmt.Sprintf("%+v", report.Checks); report.Valid || !strings.Contains(said, `no step of this rule reads "Beside it"`) {
		t.Fatalf("the author is not told: %s", said)
	}

	// With the used table gone, the step reads the one that is left.
	if err := svc.DeleteDecisionTable(ctx, used.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PublishLogic(ctx, key, "the other one"); err != nil {
		t.Fatalf("publish after the used table was deleted: %v", err)
	}
	if live := liveTables(t, ctx, svc, key); fmt.Sprint(live) != "[Beside it]" {
		t.Fatalf("the published rule reads %v", live)
	}
}
