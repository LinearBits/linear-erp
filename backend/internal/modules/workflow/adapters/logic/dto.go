package logic

import (
	"encoding/json"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

type SimulateLogicRequest struct {
	Input   map[string]any `json:"input"`
	TableID string         `json:"tableId,omitempty"`
}

type ExecuteLogicRequest struct {
	Input            map[string]any
	TableID          string
	RequirePublished bool
}

// UpsertLogicGraphRequest saves the draft graph. Version is the bundle's
// graphVersion the edit is based on; a stale version is answered with 409.
type UpsertLogicGraphRequest struct {
	Graph   wftypes.WorkflowGraph `json:"graph"`
	Version *string               `json:"version,omitempty"`
}

// ResetLogicStepsRequest gives a rule the ERP's own steps back, without the
// optional ones LeaveOut names by their type. Version is as in
// UpsertLogicGraphRequest.
type ResetLogicStepsRequest struct {
	LeaveOut []string `json:"leaveOut,omitempty"`
	Version  *string  `json:"version,omitempty"`
}

// UpdateLogicEntityLinksRequest replaces the record types a rule is linked to.
// EntityTypes is required: an empty list unlinks the rule from every record
// type and keeps the catalog defaults off, so a body without the field is
// refused rather than read as one.
type UpdateLogicEntityLinksRequest struct {
	EntityTypes *[]string `json:"entityTypes"`
}

type PublishLogicRequest struct {
	ChangeSummary string `json:"changeSummary"`
}

type LogicBundleExport struct {
	Version     int                   `json:"version"`
	LogicKey    string                `json:"logicKey"`
	Name        string                `json:"name,omitempty"`
	Description string                `json:"description,omitempty"`
	ExportedAt  time.Time             `json:"exportedAt"`
	Graph       wftypes.WorkflowGraph `json:"graph"`
	Tables      json.RawMessage       `json:"tables"`
}

type SaveLogicBundleTemplateRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

type UpdateLogicBundleTemplateRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
}

type StartLogicProcessRequest struct {
	Input          map[string]any `json:"input"`
	IdempotencyKey string         `json:"idempotencyKey,omitempty"`
	Async          bool           `json:"async"`
}

type SignalLogicProcessRequest struct {
	SignalName string         `json:"signalName"`
	WaitNodeID string         `json:"waitNodeId,omitempty"`
	Payload    map[string]any `json:"payload"`
}

// UpsertDecisionTableRequest creates or updates a draft table. Version is the
// table version an update is based on; a stale version is answered with 409.
type UpsertDecisionTableRequest struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Content     json.RawMessage `json:"content"`
	Version     *int64          `json:"version,omitempty"`
}

// TryRuleRequest puts a rule on a record or an action to a change that is not
// made.
type TryRuleRequest struct {
	// RecordID is the record the change is about, empty for an action about
	// none.
	RecordID string `json:"recordId"`
	// Changes are the fields the edit would write, the status with them.
	Changes map[string]any `json:"changes"`
	// Request is what the action would be asked with.
	Request map[string]any `json:"request"`
	// Content is the rule as it is on the screen, empty for the saved draft.
	Content json.RawMessage `json:"content"`
}

// Unsaved reports whether the request brings the rule it tries.
func (r TryRuleRequest) Unsaved() bool {
	return len(r.Content) > 0 && string(r.Content) != "null"
}

type EvaluateDecisionTableRequest struct {
	Input map[string]any `json:"input"`
}

// EvaluateDecisionDraftRequest is a decision document that is not saved yet
// and the input to try it with.
type EvaluateDecisionDraftRequest struct {
	Content json.RawMessage `json:"content"`
	Input   map[string]any  `json:"input"`
}
