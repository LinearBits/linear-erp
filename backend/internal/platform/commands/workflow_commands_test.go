package commands

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// recordingWorkflowPort keeps the request the handler sent to the capability.
type recordingWorkflowPort struct {
	got plugincaps.WorkflowExecutionRequest
}

func (p *recordingWorkflowPort) ExecuteByTrigger(_ context.Context, req plugincaps.WorkflowExecutionRequest) (plugincaps.WorkflowExecutionResult, error) {
	p.got = req
	return plugincaps.WorkflowExecutionResult{Queued: true}, nil
}

func (p *recordingWorkflowPort) GetExecutionStatus(context.Context, string) (map[string]any, error) {
	return nil, nil
}

// executeWorkflow forwards a workflow id or trigger key the caller chose. The
// request must say so: unmarked, the workflow capability treats a trigger key
// as a module's own trigger and starts other users' private workflows.
func TestExecuteWorkflowHandler_MarksTheRequestAsTheCallersOwn(t *testing.T) {
	bodies := map[string]string{
		"trigger key as workflow id": `{"tenant_id":"t1","company_id":"c1","workflow_id":"trigger:manual"}`,
		"trigger named in payload":   `{"tenant_id":"t1","company_id":"c1","workflow_id":"wf-1","trigger":"pos.session.closed"}`,
		"workflow id":                `{"tenant_id":"t1","company_id":"c1","workflow_id":"wf-1"}`,
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			cmd, err := ExecuteWorkflowFromJSON(json.RawMessage(body))
			if err != nil {
				t.Fatal(err)
			}
			port := &recordingWorkflowPort{}
			if _, err := (ExecuteWorkflowHandler{Workflow: port}).Handle(context.Background(), cmd); err != nil {
				t.Fatal(err)
			}
			if !port.got.RequestedByUser {
				t.Fatalf("request = %+v, want it marked as requested by the user", port.got)
			}
			if port.got.WorkflowID != cmd.WorkflowID || port.got.TenantID != "t1" || port.got.CompanyID != "c1" {
				t.Fatalf("request = %+v, want the caller's workflow id and scope", port.got)
			}
		})
	}
}
