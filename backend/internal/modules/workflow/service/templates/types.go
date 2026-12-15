package templates

import (
	"encoding/json"

	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

const (
	templateScopePlatform = wftypes.TemplateScopePlatform
	templateScopeTenant   = wftypes.TemplateScopeTenant
	templateScopeCompany  = wftypes.TemplateScopeCompany

	logicSourcePlatform = "platform_default"
	logicSourceTenant   = "tenant_override"
	logicSourceCompany  = wftypes.LogicSourceCompany
)

// CatalogEntry describes a built-in or tenant logic domain (catalog slice used at resolve time).
type CatalogEntry struct {
	Key            string
	Title          string
	Description    string
	Representation string
	InputSchema    json.RawMessage
	OutputSchema   json.RawMessage
}

// LogicBundle is the full tenant logic definition (graph + tables + schemas).
type LogicBundle struct {
	Key            string                        `json:"key"`
	Title          string                        `json:"title"`
	Description    string                        `json:"description"`
	Representation string                        `json:"representation"`
	Status         string                        `json:"status"`
	Source         string                        `json:"source"`
	Graph          wftypes.WorkflowGraph         `json:"graph"`
	Tables         []decisiontable.DecisionTable `json:"tables"`
	InputSchema    json.RawMessage               `json:"inputSchema,omitempty"`
	OutputSchema   json.RawMessage               `json:"outputSchema,omitempty"`
	Provenance     wftypes.TemplateProvenance    `json:"provenance,omitempty"`
	Tags           []string                      `json:"tags,omitempty"`
}

// ResolvedLogicBundle is a logic bundle with three-tier provenance.
type ResolvedLogicBundle struct {
	Bundle     *LogicBundle
	Provenance wftypes.TemplateProvenance
}

// DecisionTable is a JDM document alias for COW materialization.
type DecisionTable = decisiontable.DecisionTable

// CreateWorkflowRequest is the workflow create payload for template
// instantiation. Enabled, TemplateKey and Provenance are written by the create
// itself: the workflow's first insert carries its initial enabled state and
// its template lineage.
type CreateWorkflowRequest struct {
	Name        string
	Trigger     string
	Nodes       []wftypes.Node
	Edges       []wftypes.Edge
	Enabled     bool
	TemplateKey string
	Provenance  *wftypes.TemplateProvenance
}
