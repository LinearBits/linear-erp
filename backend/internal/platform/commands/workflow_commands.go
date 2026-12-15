package commands

import (
	"bytes"
	"context"
	"encoding/json"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// ExecuteWorkflowCmd triggers workflow execution.
type ExecuteWorkflowCmd struct {
	TenantID   string         `json:"tenant_id"`
	CompanyID  string         `json:"company_id"`
	WorkflowID string         `json:"workflow_id"`
	Payload    map[string]any `json:"payload,omitempty"`
}

func (ExecuteWorkflowCmd) Name() string { return "executeWorkflow" }

func (c ExecuteWorkflowCmd) Validate(_ context.Context) error {
	if c.TenantID == "" || c.WorkflowID == "" {
		return apperr.Validation("tenant_id and workflow_id are required")
	}
	if c.CompanyID == "" {
		return apperr.Validation("company_id is required")
	}
	return nil
}

// ExecuteWorkflowHandler runs a workflow via the workflow.execute capability port.
type ExecuteWorkflowHandler struct {
	Workflow plugincaps.WorkflowExecutePort
}

func (h ExecuteWorkflowHandler) Handle(ctx context.Context, cmd ExecuteWorkflowCmd) (any, error) {
	if h.Workflow == nil {
		return nil, apperr.NotImplemented("workflow capability unavailable")
	}
	trigger := ""
	if v, ok := cmd.Payload["trigger"].(string); ok {
		trigger = v
	}
	return h.Workflow.ExecuteByTrigger(ctx, plugincaps.WorkflowExecutionRequest{
		TenantID:    cmd.TenantID,
		CompanyID:   cmd.CompanyID,
		WorkflowID:  cmd.WorkflowID,
		Trigger:     trigger,
		PayloadData: cmd.Payload,
		// The caller chose the workflow or trigger key, so the request reaches
		// what that caller may see and nothing more.
		RequestedByUser: true,
	})
}

// ExecuteWorkflowFromJSON builds a command from a raw function payload.
//
// The known scope fields (tenant_id, company_id, workflow_id) are decoded into a
// typed struct so a mistyped value fails loudly up front rather than silently
// leaving the field empty. The full body is also retained as Payload because the
// handler forwards it wholesale (PayloadData) and reads arbitrary keys such as
// Payload["trigger"], so DisallowUnknownFields is intentionally NOT used here —
// it would reject legitimate forwarded payload keys.
func ExecuteWorkflowFromJSON(payload json.RawMessage) (ExecuteWorkflowCmd, error) {
	if len(payload) == 0 {
		return ExecuteWorkflowCmd{}, apperr.BadRequest("invalid payload: empty body")
	}
	var known struct {
		TenantID   string `json:"tenant_id"`
		CompanyID  string `json:"company_id"`
		WorkflowID string `json:"workflow_id"`
	}
	dec := json.NewDecoder(bytes.NewReader(payload))
	if err := dec.Decode(&known); err != nil {
		return ExecuteWorkflowCmd{}, apperr.BadRequest("invalid payload: " + err.Error())
	}
	var data map[string]any
	if err := json.Unmarshal(payload, &data); err != nil {
		return ExecuteWorkflowCmd{}, apperr.BadRequest("invalid payload: " + err.Error())
	}
	return ExecuteWorkflowCmd{
		TenantID:   known.TenantID,
		CompanyID:  known.CompanyID,
		WorkflowID: known.WorkflowID,
		Payload:    data,
	}, nil
}
