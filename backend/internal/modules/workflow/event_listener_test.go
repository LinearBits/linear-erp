package workflow

import (
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	workflowtriggers "github.com/LinearBits/linear-erp/internal/modules/workflow/service/triggers"
)

func TestWorkflowMatchesEvent(t *testing.T) {
	wf := wftypes.Workflow{
		Enabled: true,
		Nodes: []wftypes.Node{
			{
				Type:   "receive-erp-event",
				Inputs: []wftypes.Parameter{{Name: "eventName", Value: "stock.low"}},
			},
		},
	}
	if !workflowMatchesEvent(wf, events.StockLow) {
		t.Fatal("expected stock.low to match stock.low workflow")
	}
	if workflowMatchesEvent(wf, events.SaleCreated) {
		t.Fatal("sale.created should not match low_stock workflow")
	}
}

func TestWorkflowMatchesEvent_AuthLoginSucceeded(t *testing.T) {
	wf := wftypes.Workflow{
		Enabled: true,
		Nodes: []wftypes.Node{
			{
				Type:   "receive-erp-event",
				Inputs: []wftypes.Parameter{{Name: "eventName", Value: "auth.login.succeeded"}},
			},
		},
	}
	if !workflowMatchesEvent(wf, events.AuthLoginSucceeded) {
		t.Fatal("expected auth.login.succeeded to match login post-actions workflow")
	}
	if workflowMatchesEvent(wf, events.AuthLoginFailed) {
		t.Fatal("auth.login.failed should not match login succeeded workflow")
	}
}

func TestWorkflowMatchesEvent_AuthLoginFailed(t *testing.T) {
	wf := wftypes.Workflow{
		Enabled: true,
		Nodes: []wftypes.Node{
			{
				Type:   "receive-erp-event",
				Inputs: []wftypes.Parameter{{Name: "eventName", Value: "auth.login.failed"}},
			},
		},
	}
	if !workflowMatchesEvent(wf, events.AuthLoginFailed) {
		t.Fatal("expected auth.login.failed to match failed login alert workflow")
	}
}

func TestWorkflowMatchesEvent_ExpenseSubmitted(t *testing.T) {
	wf := wftypes.Workflow{
		Enabled: true,
		Nodes: []wftypes.Node{
			{
				Type:   "receive-erp-event",
				Inputs: []wftypes.Parameter{{Name: "eventName", Value: "expense.submitted"}},
			},
		},
	}
	if !workflowMatchesEvent(wf, events.ExpenseSubmitted) {
		t.Fatal("expected expense.submitted to match expense approval workflow")
	}
	if workflowMatchesEvent(wf, events.ExpenseApproved) {
		t.Fatal("expense.approved should not match expense.submitted workflow")
	}
}

func TestWorkflowMatchesEvent_SaleCreatedAlias(t *testing.T) {
	wf := wftypes.Workflow{
		Enabled: true,
		Nodes: []wftypes.Node{
			{
				Type:   "receive-erp-event",
				Inputs: []wftypes.Parameter{{Name: "eventName", Value: "sale.created"}},
			},
		},
	}
	if !workflowMatchesEvent(wf, events.SaleCreated) {
		t.Fatal("expected sale.created to match sale.created workflow")
	}
	if workflowMatchesEvent(wf, events.StockLow) {
		t.Fatal("stock.low should not match sale.created workflow")
	}
}

// TestTriggerScopeFallsBackToTriggerTenant guards against a regression where
// WorkflowStore.ListWorkflows returns workflows with empty TenantID/CompanyID
// (those columns aren't in workflowSelectCols), which previously caused
// GetWorkflow to be called with an empty tenant_id and fail with
// "invalid input syntax for type uuid" for ERP-event-triggered workflows.
func TestTriggerScopeFallsBackToTriggerTenant(t *testing.T) {
	// Simulates a workflow returned by ListWorkflows: no TenantID/CompanyID set.
	wf := wftypes.Workflow{}

	scope := workflowtriggers.TriggerScope(wf, &nodes.ERPTriggerData{
		TenantID:  "tenant-uuid-1",
		CompanyID: "company-1",
		ActorID:   "user-7",
	})
	if scope.TenantID != "tenant-uuid-1" {
		t.Fatalf("expected TenantID from trigger data, got %q", scope.TenantID)
	}
	if scope.CompanyID != "company-1" {
		t.Fatalf("expected CompanyID from trigger data, got %q", scope.CompanyID)
	}
	if scope.UserID != "" {
		t.Fatalf("the event actor must stay trigger data, not the run's user; got UserID=%q", scope.UserID)
	}

	// No trigger tenant/company at all (and no workflow fallback either): stays empty.
	empty := workflowtriggers.TriggerScope(wf, &nodes.ERPTriggerData{})
	if empty.TenantID != "" || empty.CompanyID != "" {
		t.Fatalf("expected empty scope when neither trigger nor workflow set tenant/company, got %+v", empty)
	}
}

// workflowMatchesEvent reports whether the workflow's ERP-event trigger
// listens for eventType.
func workflowMatchesEvent(wf wftypes.Workflow, eventType events.Type) bool {
	for _, node := range wf.Nodes {
		if t, ok := workflowtriggers.EventTriggerOf("wf", node); ok && t.EventName == string(eventType) {
			return true
		}
	}
	return false
}
