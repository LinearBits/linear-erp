package workflowsvc

import "time"

// Secret is a named encrypted value scoped to a company.
type Secret struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Value     string    `json:"value,omitempty"`
	TenantID  string    `json:"-"`
	CompanyID string    `json:"-"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// WorkflowTriggerRow is the webhook endpoint binding of a workflow.
type WorkflowTriggerRow struct {
	WorkflowID string    `json:"workflowId"`
	ResourceID string    `json:"resourceId,omitempty"`
	EndpointID string    `json:"endpointId,omitempty"`
	Active     bool      `json:"active"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// LayoutPosition holds canvas coordinates for layout evaluation.
type LayoutPosition struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// LayoutEvaluateNode is a node input for layout evaluation.
type LayoutEvaluateNode struct {
	ID       string         `json:"id"`
	Width    float64        `json:"width"`
	Height   float64        `json:"height"`
	Position LayoutPosition `json:"position"`
}

// LayoutEvaluateEdge connects nodes for layout evaluation.
type LayoutEvaluateEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

// LayoutEvaluateRequest is the body for POST /layout/evaluate.
type LayoutEvaluateRequest struct {
	Nodes     []LayoutEvaluateNode `json:"nodes"`
	Edges     []LayoutEvaluateEdge `json:"edges"`
	Direction string               `json:"direction"`
	NodeSep   float64              `json:"nodeSep"`
	RankSep   float64              `json:"rankSep"`
}

// LayoutEvaluateResponse is the layout evaluation result.
type LayoutEvaluateResponse struct {
	Nodes []LayoutEvaluateNode `json:"nodes"`
}
