package types

import (
	"encoding/json"
	"time"
)

// CreateWorkflowRequest is the body accepted by POST /workflows. A workflow is
// created disabled unless Enabled is true, so a half-built automation never
// fires on live triggers.
type CreateWorkflowRequest struct {
	Name        string         `json:"name"        validate:"required"`
	Description string         `json:"description"`
	Trigger     string         `json:"trigger"     validate:"required"`
	Runtime     string         `json:"runtime"`
	Kind        string         `json:"kind,omitempty"`
	Status      string         `json:"status,omitempty"`
	Tags        []string       `json:"tags,omitempty"`
	Enabled     *bool          `json:"enabled,omitempty"`
	Nodes       []Node         `json:"nodes"`
	Edges       []Edge         `json:"edges"`
	View        map[string]any `json:"view,omitempty"`
}

// UpdateWorkflowRequest is the body accepted by PUT /workflows/{id}. Version is
// the updatedAt the edit is based on; the HTTP API requires it.
type UpdateWorkflowRequest struct {
	Name        string         `json:"name"        validate:"required"`
	Description *string        `json:"description"`
	Trigger     string         `json:"trigger"     validate:"required"`
	Runtime     string         `json:"runtime"`
	Kind        string         `json:"kind,omitempty"`
	Status      string         `json:"status,omitempty"`
	Tags        []string       `json:"tags,omitempty"`
	Enabled     *bool          `json:"enabled"`
	Version     *time.Time     `json:"version,omitempty"`
	Nodes       []Node         `json:"nodes"`
	Edges       []Edge         `json:"edges"`
	View        map[string]any `json:"view,omitempty"`
}

// SetEnabledRequest is the body accepted by PATCH /workflows/{id}/enabled.
// Version is the updatedAt the toggle is based on; the HTTP API requires it.
type SetEnabledRequest struct {
	Enabled bool       `json:"enabled"`
	Version *time.Time `json:"version,omitempty"`
}

// ListWorkflowsMeta carries pagination metadata for the workflow list response.
type ListWorkflowsMeta struct {
	Total int `json:"total"`
	Page  int `json:"page"`
	Size  int `json:"size"`
}

// ListWorkflowsResponse wraps the workflows array with pagination metadata.
// Shape: { "workflows": [...], "meta": { "total": N, "page": 1, "size": 20 } }
type ListWorkflowsResponse struct {
	Workflows []Workflow        `json:"workflows"`
	Meta      ListWorkflowsMeta `json:"meta"`
}

// ListExecutionsMeta carries pagination metadata for the run history. Total
// counts every run matching the filters, not just the page; it is -1 on a
// page asked for by cursor, which is not counted.
type ListExecutionsMeta struct {
	Total int `json:"total"`
	Page  int `json:"page"`
	Size  int `json:"size"`
	// NextCursor asks for the following page (?cursor=); absent on the last page.
	NextCursor string `json:"nextCursor,omitempty"`
}

// ListExecutionsResponse wraps one page of run history.
// Shape: { "executions": [...], "meta": { "total": N, "page": 1, "size": 20 } }
type ListExecutionsResponse struct {
	Executions []WorkflowExecution `json:"executions"`
	Meta       ListExecutionsMeta  `json:"meta"`
}

// TriggerTestResponse is returned by POST /workflows/{id}/trigger-test.
type TriggerTestResponse struct {
	ExecutionID string         `json:"executionId"`
	Status      string         `json:"status"`
	Mode        string         `json:"mode,omitempty"`
	Captured    map[string]any `json:"captured,omitempty"`
}

// ListTemplatesResponse wraps the templates array ({templates:[...]}).
type ListTemplatesResponse struct {
	Templates []WorkflowTemplate `json:"templates"`
}

// CreateTemplateRequest is the body accepted by POST /{tenantId}/canvas/templates.
// It accepts a graph (nodes/edges) plus presentation metadata. The frontend
// "save current as template" action posts the active CanvasDocument shaped to
// this contract.
type CreateTemplateRequest struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Icon        string         `json:"icon"`
	Tags        []string       `json:"tags"`
	Trigger     string         `json:"trigger"`
	Nodes       []Node         `json:"nodes"`
	Edges       []Edge         `json:"edges"`
	View        map[string]any `json:"view,omitempty"`
}

// InstantiateTemplateRequest is the body accepted by POST /{tenantId}/canvas/templates/{id}/instantiate.
// The new workflow is disabled unless Enabled is true.
type InstantiateTemplateRequest struct {
	Name    string `json:"name,omitempty"`
	Enabled bool   `json:"enabled,omitempty"`
	// Language is the installer's UI language ("ar", "en"). A built-in
	// template is installed in it: step names and the texts its steps send
	// (titles, messages, emails). Empty or unknown installs the English one.
	Language string `json:"language,omitempty"`
	// Settings are the values for the template's settings by key, as text
	// ("1500", "manager"). A setting left out keeps its default.
	Settings map[string]string `json:"settings,omitempty"`
}

// UpdateTemplateRequest is the body accepted by PUT /{tenantId}/canvas/templates/{id}.
type UpdateTemplateRequest struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Icon        string         `json:"icon"`
	Tags        []string       `json:"tags"`
	Trigger     string         `json:"trigger"`
	Nodes       []Node         `json:"nodes"`
	Edges       []Edge         `json:"edges"`
	View        map[string]any `json:"view,omitempty"`
}

// ListNodeTypesResponse wraps the available node types. The json tag matches the
// visualizer contract (GetNodeTypesResponse.nodeTypes in @escapeflow/types).
type ListNodeTypesResponse struct {
	Types json.RawMessage `json:"nodeTypes"`
}

// Start points of a retry (RetryExecutionRequest.From).
const (
	// RetryFromStart runs every step again.
	RetryFromStart = "start"
	// RetryFromFailed keeps the steps the run completed and resumes at the
	// step that failed.
	RetryFromFailed = "failed"
)

// RetryExecutionRequest is the optional body of POST /executions/{id}/retry.
// Without a body, or without from, the retry starts from the beginning.
type RetryExecutionRequest struct {
	From string `json:"from,omitempty"`
}

// ExpressionPreviewRequest is the body for POST /expression/preview.
type ExpressionPreviewRequest struct {
	Expression      string                    `json:"expression"`
	Context         map[string]any            `json:"context,omitempty"`
	UpstreamOutputs map[string]map[string]any `json:"upstreamOutputs,omitempty"`
	NodeOutputs     map[string]map[string]any `json:"nodeOutputs,omitempty"`
	Env             map[string]any            `json:"env,omitempty"`
	Workflow        map[string]any            `json:"workflow,omitempty"`
}

// ExpressionPreviewResponse is returned by POST /expression/preview.
type ExpressionPreviewResponse struct {
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
	Type   string `json:"type,omitempty"`
	// Warnings are what a run would record on the step for this expression: a
	// field it read that the sample record does not have resolves to blank.
	Warnings []NodeWarning `json:"warnings,omitempty"`
}

// ExpressionFunctionInfo describes a helper exposed to the expression editor.
type ExpressionFunctionInfo struct {
	Name        string `json:"name"`
	Category    string `json:"category"`
	Signature   string `json:"signature"`
	Description string `json:"description"`
	Example     string `json:"example,omitempty"`
}

// ExpressionVariableInfo describes a top-level expression binding.
type ExpressionVariableInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Example     string `json:"example,omitempty"`
}

// ListExpressionFunctionsResponse is returned by GET /expression/functions.
type ListExpressionFunctionsResponse struct {
	Functions []ExpressionFunctionInfo `json:"functions"`
	Variables []ExpressionVariableInfo `json:"variables"`
}

// RunNodeRequest is the body for POST /workflows/{id}/run-node.
type RunNodeRequest struct {
	NodeID          string                    `json:"nodeId"`
	NodeType        string                    `json:"nodeType,omitempty"`
	Inputs          map[string]any            `json:"inputs,omitempty"`
	UpstreamOutputs map[string]map[string]any `json:"upstreamOutputs,omitempty"`
	UsePin          bool                      `json:"usePin,omitempty"`
}

// RunNodeResponse wraps a single node execution result.
type RunNodeResponse struct {
	NodeExecution NodeExecution `json:"nodeExecution"`
}

// CreateDatasetRequest is the body accepted by POST /datasets.
type CreateDatasetRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// UpdateDatasetRequest is the body accepted by PUT /datasets/{id}.
type UpdateDatasetRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// AddDatasetItemRequest is the body accepted by POST /datasets/{id}/items.
type AddDatasetItemRequest struct {
	Title    string         `json:"title"`
	Content  string         `json:"content"`
	Metadata map[string]any `json:"metadata"`
}

// UpdateDatasetItemRequest is the body accepted by PUT /datasets/{id}/items/{itemId}.
// It replaces the item's title, content and metadata.
type UpdateDatasetItemRequest = AddDatasetItemRequest

// ExecuteNodeRequest is the body for POST /{tenantId}/workflows/execute-node.
type ExecuteNodeRequest struct {
	Node            Node                      `json:"node"`
	Inputs          map[string]any            `json:"inputs,omitempty"`
	UpstreamOutputs map[string]map[string]any `json:"upstreamOutputs,omitempty"`
}

// ListDatasetsResponse wraps the datasets array ({datasets:[...]}).
type ListDatasetsResponse struct {
	Datasets []Dataset `json:"datasets"`
}

// Dataset is a named collection of text documents that the dataset-ai-search
// node queries via PostgreSQL full-text search.
type Dataset struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	ItemCount   int       `json:"itemCount"`
	TenantID    string    `json:"-"`
	CompanyID   string    `json:"-"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// DatasetFile is an uploaded file of a dataset. The file is stored as Chunks
// consecutive passages so each can be indexed and returned as a search hit.
type DatasetFile struct {
	Key      string    `json:"key"`
	Size     int       `json:"size"`
	Chunks   int       `json:"chunks"`
	Uploaded time.Time `json:"uploaded"`
}

// DatasetItem is a single document within a dataset.
type DatasetItem struct {
	ID        string         `json:"id"`
	DatasetID string         `json:"datasetId"`
	Title     string         `json:"title,omitempty"`
	Content   string         `json:"content"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	TenantID  string         `json:"-"`
	CompanyID string         `json:"-"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
}
