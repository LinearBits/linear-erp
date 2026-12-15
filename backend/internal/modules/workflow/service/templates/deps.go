package templates

import (
	"context"
	"encoding/json"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// RevisionOverlay applies published revision content onto platform templates.
type RevisionOverlay interface {
	ApplyPublishedLogicTemplateContent(t *wftypes.PlatformLogicTemplate, raw json.RawMessage) error
	ApplyPublishedWorkflowTemplateContent(t *wftypes.PlatformWorkflowTemplate, raw json.RawMessage) error
}

// Hooks wires workflow-root catalog and lifecycle callbacks into template orchestration.
type Hooks struct {
	CatalogEntryByKey      func(logicKey string) *CatalogEntry
	ApplyDefaultEntityTags func(graph *wftypes.WorkflowGraph, logicKey string)
	EntityTypesFromTags    func(tags []string) []string
	CreateWorkflow         func(ctx context.Context, req CreateWorkflowRequest) (*wftypes.Workflow, error)
	// ApprovalGateEnabled reports whether the tenant requires a second
	// approver before a change reaches production.
	ApprovalGateEnabled func(ctx context.Context) bool
}
