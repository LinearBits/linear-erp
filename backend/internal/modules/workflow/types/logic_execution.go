package types

import (
	"encoding/json"
	"time"
)

// LogicExecution records one logic key evaluation for audit and debugging.
// The logic service writes it and the store keeps it; they share this type.
type LogicExecution struct {
	ID              string `json:"id"`
	LogicKey        string `json:"logicKey"`
	WorkflowID      string `json:"workflowId,omitempty"`
	DecisionTableID string `json:"decisionTableId,omitempty"`
	// EntityType and EntityID name the record the decision was about, empty for
	// a rule that was asked about none.
	EntityType string          `json:"entityType,omitempty"`
	EntityID   string          `json:"entityId,omitempty"`
	Status     string          `json:"status"`
	Input      json.RawMessage `json:"input"`
	Output     json.RawMessage `json:"output,omitempty"`
	Error      string          `json:"error,omitempty"`
	Trace      json.RawMessage `json:"trace,omitempty"`
	DurationMs int             `json:"durationMs,omitempty"`
	TenantID   string          `json:"-"`
	CompanyID  string          `json:"-"`
	CreatedAt  time.Time       `json:"createdAt"`
	// AskedBy is kept in the trace under "asked_by".
	AskedBy *AskedBy `json:"askedBy,omitempty"`
}

// AskedBy says who asked a rule: the person, and the run of a workflow when one
// asked in its work. The names are filled in for whoever reads it.
type AskedBy struct {
	UserID       string `json:"userId,omitempty"`
	Name         string `json:"name,omitempty"`
	WorkflowID   string `json:"workflowId,omitempty"`
	WorkflowName string `json:"workflowName,omitempty"`
	RunID        string `json:"runId,omitempty"`
}
