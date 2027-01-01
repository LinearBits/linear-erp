//go:build integration

package workflow

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/changenotify"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func buildSLADecisionTreeJDM(vipResolutionHours, standardResolutionHours int) json.RawMessage {
	doc := map[string]any{
		"nodes": []any{
			map[string]any{"id": "req", "type": "inputNode", "name": "Start", "position": map[string]any{"x": 40, "y": 200}},
			map[string]any{
				"id": "sw", "type": "switchNode", "name": "Priority split",
				"position": map[string]any{"x": 300, "y": 200},
				"content": map[string]any{
					"hitPolicy": "first",
					"statements": []any{
						map[string]any{"id": "vip", "condition": `customer_tier == "vip" or priority == "urgent"`},
						map[string]any{"id": "other", "condition": ""},
					},
				},
			},
			map[string]any{
				"id": "vip_tbl", "type": "decisionTableNode", "name": "VIP SLA",
				"position": map[string]any{"x": 600, "y": 80},
				"content": map[string]any{
					"hitPolicy": "first",
					"inputs":    []any{map[string]any{"id": "i1", "field": "priority", "name": "Priority", "type": "expression"}},
					"outputs": []any{
						map[string]any{"id": "o1", "field": "first_response_hours", "name": "First response", "type": "expression"},
						map[string]any{"id": "o2", "field": "resolution_hours", "name": "Resolution", "type": "expression"},
						map[string]any{"id": "o3", "field": "escalation_role", "name": "Escalation", "type": "expression"},
					},
					"rules": []any{
						map[string]any{"_id": "r1", "i1": "", "o1": "1", "o2": strconv.Itoa(vipResolutionHours), "o3": `"company_admin"`},
					},
				},
			},
			map[string]any{
				"id": "std_expr", "type": "expressionNode", "name": "Standard SLA",
				"position": map[string]any{"x": 600, "y": 320},
				"content": map[string]any{
					"passThrough": false,
					"expressions": []any{
						map[string]any{"id": "e1", "key": "first_response_hours", "value": "8"},
						map[string]any{"id": "e2", "key": "resolution_hours", "value": strconv.Itoa(standardResolutionHours)},
						map[string]any{"id": "e3", "key": "escalation_role", "value": `"supervisor"`},
					},
				},
			},
			map[string]any{"id": "res", "type": "outputNode", "name": "Answer", "position": map[string]any{"x": 920, "y": 200}},
		},
		"edges": []any{
			map[string]any{"id": "e-req-sw", "sourceId": "req", "targetId": "sw", "type": "edge"},
			map[string]any{"id": "e-sw-vip", "sourceId": "sw", "sourceHandle": "vip", "targetId": "vip_tbl", "type": "edge"},
			map[string]any{"id": "e-sw-std", "sourceId": "sw", "sourceHandle": "other", "targetId": "std_expr", "type": "edge"},
			map[string]any{"id": "e-vip-res", "sourceId": "vip_tbl", "targetId": "res", "type": "edge"},
			map[string]any{"id": "e-std-res", "sourceId": "std_expr", "targetId": "res", "type": "edge"},
		},
	}
	raw, _ := json.Marshal(doc)
	return raw
}

// End to end on PostgreSQL: saving, updating, publishing, and unpublishing a
// multi-step decision tree emits real-time changenotify events, isolates draft
// edits from live runs, and takes effect immediately in both direct rule
// evaluations and live business-rule workflow nodes.
func TestDecisionTree_RealtimePublishAndWorkflowEffect_Integration(t *testing.T) {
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
		TxMgr: testutil.NoOpTxManager{},
	})
	if err := svc.EnsurePlatformLogicTemplates(ctx); err != nil {
		t.Fatal(err)
	}
	// Disable approval gate so publish goes live immediately (real-time).
	if err := svc.SetLogicApprovalGate(ctx, false); err != nil {
		t.Fatalf("disable approval gate: %v", err)
	}

	var mu sync.Mutex
	var events []changenotify.Event
	unsub := changenotify.Subscribe(func(ev changenotify.Event) {
		if ev.TenantID != logicIntTenantID {
			return
		}
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	})
	defer unsub()

	const ruleKey = "support.sla_policy"
	// Clean any prior draft/revisions for support.sla_policy in this test tenant.
	_, _ = db.Exec(ctx, `DELETE FROM decision_tables WHERE tenant_id = $1 AND logic_key = $2`, logicIntTenantID, ruleKey)
	_, _ = db.Exec(ctx, `DELETE FROM code_revisions WHERE tenant_id = $1 AND resource_type = 'logic' AND resource_id = $2`, logicIntTenantID, ruleKey)

	// 1. Create v1 decision tree (VIP -> 2h resolution, standard -> 48h).
	v1Table, err := svc.CreateDecisionTable(ctx, ruleKey, decisiontable.UpsertDecisionTableRequest{
		Name:    "VIP Decision Tree v1",
		Content: buildSLADecisionTreeJDM(2, 48),
	})
	if err != nil {
		t.Fatalf("create decision tree v1: %v", err)
	}
	if _, err := svc.PublishLogic(ctx, ruleKey, "publish tree v1"); err != nil {
		t.Fatalf("publish tree v1: %v", err)
	}

	// Verify immediate live effect for v1.
	vipInput := map[string]any{"priority": "normal", "customer_tier": "vip", "category": "billing"}
	v1Out, err := svc.ExecuteLogic(ctx, ruleKey, ExecuteLogicRequest{Input: vipInput, RequirePublished: true})
	if err != nil {
		t.Fatalf("execute v1 live: %v", err)
	}
	if got := v1Out.Output["resolution_hours"]; got != float64(2) {
		t.Fatalf("v1 live resolution_hours = %#v, want 2", got)
	}

	// 2. Update draft to v2 (VIP -> 1h resolution, standard -> 24h) WITHOUT publishing yet.
	if _, err := svc.UpdateDecisionTable(ctx, v1Table.ID, decisiontable.UpsertDecisionTableRequest{
		Name:    "VIP Decision Tree v2",
		Content: buildSLADecisionTreeJDM(1, 24),
	}); err != nil {
		t.Fatalf("update decision tree v2: %v", err)
	}
	// Draft simulate sees v2 (1h), live STILL sees v1 (2h)!
	draftOut, err := svc.ExecuteLogic(ctx, ruleKey, ExecuteLogicRequest{Input: vipInput, RequirePublished: false})
	if err != nil {
		t.Fatalf("simulate v2 draft: %v", err)
	}
	if got := draftOut.Output["resolution_hours"]; got != float64(1) {
		t.Fatalf("v2 draft resolution_hours = %#v, want 1", got)
	}
	stillV1, err := svc.ExecuteLogic(ctx, ruleKey, ExecuteLogicRequest{Input: vipInput, RequirePublished: true})
	if err != nil {
		t.Fatalf("execute v1 while v2 draft pending: %v", err)
	}
	if got := stillV1.Output["resolution_hours"]; got != float64(2) {
		t.Fatalf("live resolution_hours before publish = %#v, want 2", got)
	}

	// 3. Publish v2 and verify IMMEDIATE real-time effect in live evaluation AND workflow execution!
	if _, err := svc.PublishLogic(ctx, ruleKey, "publish tree v2"); err != nil {
		t.Fatalf("publish tree v2: %v", err)
	}
	v2Out, err := svc.ExecuteLogic(ctx, ruleKey, ExecuteLogicRequest{Input: vipInput, RequirePublished: true})
	if err != nil {
		t.Fatalf("execute v2 live: %v", err)
	}
	if got := v2Out.Output["resolution_hours"]; got != float64(1) {
		t.Fatalf("v2 live resolution_hours = %#v, want 1", got)
	}

	// Run a workflow with a business-rule step — must immediately pick up v2 (1h)!
	wf := &wftypes.Workflow{
		ID: "tree-realtime-wf", Name: "SLA tree flow", TenantID: logicIntTenantID, CompanyID: logicIntCompanyID,
		Nodes: []wftypes.Node{
			{ID: "sla", Type: "business-rule", Inputs: []wftypes.Parameter{
				{Name: "ruleKey", Value: ruleKey},
				{Name: "input", Value: vipInput},
			}},
		},
	}
	exec, err := svc.exec.ExecuteWithEnv(ctx, wf, svc.EnvForContext(ctx))
	if err != nil {
		t.Fatalf("run workflow with updated tree: %v", err)
	}
	if exec.Status != wftypes.StatusCompleted {
		t.Fatalf("workflow status = %s (%s)", exec.Status, exec.Error)
	}
	stepOut, _ := exec.NodeExecutions[0].Outputs["output"].(map[string]any)
	if got := stepOut["resolution_hours"]; got != float64(1) {
		t.Fatalf("workflow business-rule resolution_hours = %#v, want 1", got)
	}

	// 4. Unpublish and verify immediate fallback to platform default (vip -> 12h).
	if _, err := svc.UnpublishLogic(ctx, ruleKey); err != nil {
		t.Fatalf("unpublish: %v", err)
	}
	fallbackOut, err := svc.ExecuteLogic(ctx, ruleKey, ExecuteLogicRequest{Input: vipInput, RequirePublished: true})
	if err != nil {
		t.Fatalf("execute fallback after unpublish: %v", err)
	}
	if got := fallbackOut.Output["resolution_hours"]; got != float64(12) {
		t.Fatalf("fallback resolution_hours after unpublish = %#v, want 12", got)
	}

	// 5. Verify changenotify received KindDecisionTable on save.
	mu.Lock()
	sawDT := false
	for _, ev := range events {
		if ev.Kind == changenotify.KindDecisionTable && ev.ID == v1Table.ID {
			sawDT = true
		}
	}
	mu.Unlock()
	if !sawDT {
		t.Fatalf("expected changenotify KindDecisionTable event for %s, got %+v", v1Table.ID, events)
	}
}
