//go:build integration

package workflow

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// End to end on a real database: a company publishes its own version of a
// rule through approval, and a workflow's business-rule step decides with that
// published revision, records the decision with the rule's executions and
// lets the next step branch on where it came from.
func TestBusinessRuleStep_DecidesThePublishedCompanyRule_Integration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	ctx = withLogicIntegrationScope(ctx)
	db := testutil.OpenIntegrationPool(t, ctx)
	ensureLogicIntegrationFixtures(ctx, t, db)
	cleanupLogicIntegrationWorkflow(ctx, t, db)
	t.Cleanup(func() { cleanupLogicIntegrationWorkflow(context.Background(), t, db) })

	entityRepo := repository.NewPostgresEntityRepository(db)
	svc := NewService(ServiceDeps{
		Repo: NewRepository(db), CRUD: crud.NewCRUDPort(entityRepo), Flags: features.NewService(entityRepo),
		Pricing: logicIntegrationPricingPort{db: db}, TxMgr: testutil.NoOpTxManager{},
	})

	if err := svc.EnsurePlatformLogicTemplates(ctx); err != nil {
		t.Fatal(err)
	}
	graph, ok := platformDefaultGraph(logicIntLogicKey)
	if !ok {
		t.Fatal("missing platform graph")
	}
	noDraft := ""
	if _, err := svc.UpsertLogicGraph(ctx, logicIntLogicKey, workflowbundle.UpsertGraphRequest{Graph: *graph, Version: &noDraft}); err != nil {
		t.Fatalf("save the company draft: %v", err)
	}
	rev, err := svc.SubmitLogicForApproval(ctx, logicIntLogicKey, "business rule step integration test")
	if err != nil {
		t.Fatalf("submit for approval: %v", err)
	}
	approver := tenant.WithScope(ctx, tenant.Scope{TenantID: logicIntTenantID, CompanyID: logicIntCompanyID, UserID: "logic-int-approver", Role: "tenant_admin"})
	if _, err := svc.ApproveLogicRevision(approver, logicIntLogicKey, rev.ID); err != nil {
		t.Fatalf("approve revision: %v", err)
	}
	// The product the integration fixtures store, bought in a quantity.
	order := map[string]any{"product_id": "demo", "quantity": 3}
	before, err := svc.ListLogicExecutions(ctx, logicIntLogicKey, 50)
	if err != nil {
		t.Fatalf("list executions: %v", err)
	}

	wf := &wftypes.Workflow{
		ID: "business-rule-int", Name: "Price check", TenantID: logicIntTenantID, CompanyID: logicIntCompanyID,
		Nodes: []wftypes.Node{
			{ID: "price", Type: "business-rule", Inputs: []wftypes.Parameter{
				{Name: "ruleKey", Value: logicIntLogicKey},
				{Name: "input", Value: order},
			}},
			{ID: "gate", Type: "erp-condition", Inputs: []wftypes.Parameter{
				{Name: "cel_expression", Value: `{{ node["price"].outputs.source == "company" }}`},
			}},
			{ID: "company", Type: "erp-condition", Inputs: []wftypes.Parameter{{Name: "cel_expression", Value: "true"}}},
			{ID: "inherited", Type: "erp-condition", Inputs: []wftypes.Parameter{{Name: "cel_expression", Value: "true"}}},
		},
		Edges: []wftypes.Edge{
			{ID: "e1", Source: "price", Target: "gate"},
			{ID: "e2", Source: "gate", Target: "company", SourceOutput: "true"},
			{ID: "e3", Source: "gate", Target: "inherited", SourceOutput: "false"},
		},
	}
	exec, err := svc.exec.ExecuteWithEnv(ctx, wf, svc.EnvForContext(ctx))
	if err != nil {
		t.Fatalf("run the workflow: %v", err)
	}
	byID := map[string]wftypes.NodeExecution{}
	for _, ne := range exec.NodeExecutions {
		byID[ne.NodeID] = ne
	}
	step := byID["price"]
	if step.Status != wftypes.StatusCompleted {
		t.Fatalf("the business-rule step must decide, got %q: %s", step.Status, step.Error)
	}
	if step.Outputs["source"] != "company" || fmt.Sprint(step.Outputs["revision"]) != fmt.Sprint(rev.RevisionNumber) {
		t.Fatalf("decided by %v revision %v, want the company's revision %d", step.Outputs["source"], step.Outputs["revision"], rev.RevisionNumber)
	}
	if output, _ := step.Outputs["output"].(map[string]any); len(output) == 0 {
		t.Fatalf("the step must carry the rule's decision, got %v", step.Outputs)
	}
	if byID["company"].Status != wftypes.StatusCompleted || byID["inherited"].Status != wftypes.StatusSkipped {
		t.Fatalf("the condition must branch on the decision: company=%q inherited=%q", byID["company"].Status, byID["inherited"].Status)
	}
	after, err := svc.ListLogicExecutions(ctx, logicIntLogicKey, 50)
	if err != nil {
		t.Fatalf("list executions: %v", err)
	}
	seen := map[string]bool{}
	for _, e := range before {
		seen[e.ID] = true
	}
	recorded := 0
	for _, e := range after {
		if !seen[e.ID] {
			recorded++
		}
	}
	if recorded != 1 {
		t.Fatalf("the decision must be recorded once with the rule's executions, got %d new", recorded)
	}

	// With no rules port (inside a rule's own graph) the step fails cleanly.
	inside := svc.EnvForContext(ctx)
	inside.Rules = nil
	exec, err = svc.exec.ExecuteWithEnv(ctx, wf, inside)
	if err != nil {
		t.Fatal(err)
	}
	if exec.Status != wftypes.StatusError {
		t.Fatalf("a step without the rules port must fail, got %q", exec.Status)
	}
	var _ nodes.BusinessRuleRunner = svc
}
