package workflow

import (
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const errDecisionTableMutation = "this document is a decision table; edit it in the logic editor"

// wrapDecisionTableNotFound turns a workflow-not-found error into a clear
// client error when the id is a decision table, not a persisted workflow.
func wrapDecisionTableNotFound(isDecisionTable bool, err error) error {
	if err == nil || !apperr.IsNotFound(err) || !isDecisionTable {
		return err
	}
	return apperr.BadRequest(errDecisionTableMutation)
}

// WorkflowFromDecisionTable projects a table-only rule as a studio document so
// GET /workflows/{id} can resolve seeded decision-table ids. The canvas then
// sends the user to the Logic Editor (representation=table_only).
func WorkflowFromDecisionTable(dt decisiontable.DecisionTable) *wftypes.Workflow {
	name := dt.Name
	if name == "" {
		name = dt.LogicKey
	}
	status := dt.DraftStatus
	if status == "" {
		status = "draft"
	}
	return &wftypes.Workflow{
		ID:             dt.ID,
		Name:           name,
		Description:    dt.Description,
		Trigger:        "logic",
		Kind:           "logic",
		LogicKey:       dt.LogicKey,
		LogicStatus:    status,
		Status:         status,
		Representation: "table_only",
		TenantID:       dt.TenantID,
		CompanyID:      dt.CompanyID,
		CreatedAt:      dt.CreatedAt,
		UpdatedAt:      dt.UpdatedAt,
	}
}
