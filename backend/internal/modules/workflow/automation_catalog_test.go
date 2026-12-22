package workflow

import (
	"context"
	"encoding/json"
	"testing"

	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestExtractGraphDependencies_AllKinds(t *testing.T) {
	nodes := []wftypes.Node{
		{
			ID:   "trig",
			Type: "receive-erp-event",
			Inputs: []wftypes.Parameter{
				{Name: "eventName", Value: "invoice.paid"},
				{Name: "entityType", Value: "Invoice"},
			},
		},
		{
			ID:   "rule",
			Type: "business-rule",
			Inputs: []wftypes.Parameter{
				{Name: "ruleKey", Value: "sales.credit_check"},
			},
		},
		{
			ID:   "dt",
			Type: "decision-table",
			Inputs: []wftypes.Parameter{
				{Name: "tableId", Value: "tbl-123"},
			},
		},
		{
			ID:   "fn",
			Type: "edge-function",
			Inputs: []wftypes.Parameter{
				{Name: "functionName", Value: "score_customer"},
			},
		},
		{
			ID:   "act",
			Type: "erp-record-action",
			Inputs: []wftypes.Parameter{
				{Name: "entityType", Value: "PurchaseOrder"},
				{Name: "action", Value: "approve"},
			},
		},
		{
			ID:   "tpl",
			Type: "edge-function",
			Inputs: []wftypes.Parameter{
				{Name: "functionName", Value: "{{entity.dynamic_fn}}"},
			},
		},
	}

	deps := ExtractGraphDependencies(nodes)
	if len(deps.Rules) != 1 || deps.Rules[0].Key != "sales.credit_check" {
		t.Fatalf("rules = %+v", deps.Rules)
	}
	if len(deps.DecisionTables) != 1 || deps.DecisionTables[0].Key != "tbl-123" {
		t.Fatalf("decisionTables = %+v", deps.DecisionTables)
	}
	// Templated dynamic references are intentionally excluded from static deps.
	if len(deps.EdgeFunctions) != 1 || deps.EdgeFunctions[0].Key != "score_customer" {
		t.Fatalf("edgeFunctions = %+v", deps.EdgeFunctions)
	}
	if len(deps.Lifecycles) != 1 || deps.Lifecycles[0].EntityType != "PurchaseOrder" || deps.Lifecycles[0].Action != "approve" {
		t.Fatalf("lifecycles = %+v", deps.Lifecycles)
	}
	if len(deps.Events) != 1 || deps.Events[0].EventName != "invoice.paid" {
		t.Fatalf("events = %+v", deps.Events)
	}
	wantMods := []string{"edge_functions", "finance", "purchasing", "sales"}
	if len(deps.Modules) != len(wantMods) {
		t.Fatalf("modules = %+v, want %+v", deps.Modules, wantMods)
	}
	for i, m := range wantMods {
		if deps.Modules[i] != m {
			t.Fatalf("modules[%d] = %q, want %q", i, deps.Modules[i], m)
		}
	}
}

func TestValidateWorkflowDependencies_BlocksDisabledModuleAndBadRefs(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc := &Service{
		pluginEnabled: func(_ context.Context, _, pluginID string) (bool, error) {
			return pluginID != "edge_functions" && pluginID != "purchasing", nil
		},
	}
	wf := &wftypes.Workflow{
		ID: "wf-1",
		Nodes: []wftypes.Node{
			{ID: "fn", Type: "edge-function", Inputs: []wftypes.Parameter{{Name: "functionName", Value: "custom_fn"}}},
			{ID: "po", Type: "erp-record-action", Inputs: []wftypes.Parameter{{Name: "entityType", Value: "PurchaseOrder"}, {Name: "action", Value: "nonexistent"}}},
			{ID: "proc", Type: "business-rule", Inputs: []wftypes.Parameter{{Name: "ruleKey", Value: "approval.route"}}},
			{ID: "missing", Type: "business-rule", Inputs: []wftypes.Parameter{{Name: "ruleKey", Value: "nope.rule"}}},
		},
	}
	issues := svc.ValidateWorkflowDependencies(ctx, wf)
	byNode := make(map[string][]string)
	for _, issue := range issues {
		byNode[issue.NodeID] = append(byNode[issue.NodeID], issue.Message)
	}
	for _, nodeID := range []string{"fn", "po", "proc", "missing"} {
		if len(byNode[nodeID]) == 0 {
			t.Errorf("expected dependency error for node %q, got issues=%+v", nodeID, issues)
		}
	}
}

func TestCollectLifecycleActions_MergesLiveRegistry(t *testing.T) {
	reg := functions.NewRegistry()
	reg.RegisterFunc("customApproveWidget", func(context.Context, json.RawMessage) (any, error) {
		return nil, nil
	}, functions.WithLifecycle(functions.Lifecycle{
		Entity:         "Product",
		Verb:           "certify",
		ReasonKey:      "note",
		ReasonRequired: true,
	}))
	svc := &Service{
		erpFunctions: func() *functions.Registry { return reg },
	}
	actions := svc.collectLifecycleActions(
		map[string]string{"product": "Product"},
		map[string]string{"product": "catalog"},
		func(string) bool { return true },
	)
	found := false
	for _, a := range actions {
		if a.EntityType == "Product" && a.Action == "certify" {
			found = true
			if a.Function != "customApproveWidget" || a.Reason != "required" || a.Module != "catalog" || !a.ModuleEnabled {
				t.Fatalf("unexpected dynamic lifecycle action: %+v", a)
			}
		}
	}
	if !found {
		t.Fatal("expected dynamically registered lifecycle verb Product.certify in catalog")
	}
}

func TestMatchDependency_ModulesAndEntities(t *testing.T) {
	nodes := []wftypes.Node{
		{ID: "n1", Type: "edge-function", Inputs: []wftypes.Parameter{{Name: "functionName", Value: "vip_score"}}},
		{ID: "n2", Type: "erp-update-entity", Inputs: []wftypes.Parameter{{Name: "entityType", Value: "Invoice"}}},
	}
	if hits := matchDependency(nodes, "edge_function", "vip_score"); len(hits) != 1 || hits[0] != "n1" {
		t.Fatalf("edge_function hits = %+v", hits)
	}
	if hits := matchDependency(nodes, "entity", "invoice"); len(hits) != 1 || hits[0] != "n2" {
		t.Fatalf("entity hits = %+v", hits)
	}
	if hits := matchDependency(nodes, "module", "edge_functions"); len(hits) != 1 || hits[0] != "n1" {
		t.Fatalf("module hits = %+v", hits)
	}
	if hits := matchDependency(nodes, "module", "finance"); len(hits) != 1 || hits[0] != "n2" {
		t.Fatalf("finance module hits = %+v", hits)
	}
}

func TestPublishedWorkflowOverlayAndStatus(t *testing.T) {
	wf := &wftypes.Workflow{
		ID:                  "wf-1",
		Name:                "Draft Name",
		Enabled:             true,
		PublishedRevisionID: "",
	}
	workflowsvc.SetWorkflowDraftStatus(wf, true)
	if wf.DraftStatus != "draft" || !wf.HasUnpublishedChanges {
		t.Fatalf("expected unpublished draft status, got %+v", wf)
	}
	wf.PublishedRevisionID = "rev-1"
	workflowsvc.SetWorkflowDraftStatus(wf, false)
	if wf.DraftStatus != "published" || wf.HasUnpublishedChanges {
		t.Fatalf("expected published status, got %+v", wf)
	}
	_ = coderevision.ResourceWorkflow
}

func TestExtractGraphDependencies_DecisionTableLogicKey(t *testing.T) {
	nodes := []wftypes.Node{
		{
			ID:   "tbl",
			Type: "decision-table",
			Metadata: map[string]string{
				"tableId":  "platform-default",
				"logicKey": "promotions.apply",
			},
		},
	}
	deps := ExtractGraphDependencies(nodes)
	if len(deps.Rules) != 1 || deps.Rules[0].Key != "promotions.apply" || deps.Rules[0].NodeID != "tbl" {
		t.Fatalf("expected logicKey rule dep for decision-table metadata, got %+v", deps.Rules)
	}
	if len(deps.DecisionTables) != 1 || deps.DecisionTables[0].Key != "platform-default" {
		t.Fatalf("expected tableId dep for decision-table metadata, got %+v", deps.DecisionTables)
	}
	if hits := matchDependency(nodes, "rule", "promotions.apply"); len(hits) != 1 || hits[0] != "tbl" {
		t.Fatalf("expected matchDependency rule hit for logic-graph decision-table, got %+v", hits)
	}
	if hits := matchDependency(nodes, "module", "sales"); len(hits) != 1 {
		t.Fatalf("expected sales module dependency from promotions.apply, got %+v", hits)
	}
}
