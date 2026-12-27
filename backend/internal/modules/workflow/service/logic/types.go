package logic

import (
	"encoding/json"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// LogicExecution records one logic key evaluation for audit and debugging.
type LogicExecution = wftypes.LogicExecution

// ExecuteLogicRequest asks for one evaluation of a logic key.
type ExecuteLogicRequest struct {
	Input map[string]any
	// TableID evaluates that one decision table of the rule instead of the
	// rule's graph or own table.
	TableID string
	// RequirePublished evaluates what production runs; false evaluates the
	// company draft (simulate).
	RequirePublished bool
	// About names the record the decision is about; it is kept with the run.
	About RecordRef
	// Keep is given the output of a run that did not fail and what stores the
	// run among the rule's runs, for a caller that stores only some of them or
	// waits with it. Without it every run is stored at once.
	Keep func(output map[string]any, store func())
}

// RecordRef names a record of the ERP.
type RecordRef struct {
	Entity string
	ID     string
}

// SimulateLogicResponse is the result of one evaluation. Error reports a
// failed evaluation; the HTTP call itself still succeeds.
type SimulateLogicResponse struct {
	Output map[string]any `json:"output"`
	Trace  map[string]any `json:"trace,omitempty"`
	// FallbackUsed marks a simulate result that comes from the rule's own
	// table because its graph failed; Trace carries the graph error.
	FallbackUsed bool   `json:"fallbackUsed"`
	Error        string `json:"error,omitempty"`
}

type LogicProcessRun struct {
	ID             string          `json:"id"`
	LogicKey       string          `json:"logicKey"`
	Status         string          `json:"status"`
	IdempotencyKey string          `json:"idempotencyKey,omitempty"`
	Input          json.RawMessage `json:"input"`
	Output         json.RawMessage `json:"output,omitempty"`
	Error          string          `json:"error,omitempty"`
	Trace          json.RawMessage `json:"trace,omitempty"`
	WaitNodeID     string          `json:"waitNodeId,omitempty"`
	WaitSignalName string          `json:"waitSignalName,omitempty"`
	// WaitContext is the context a waiting run paused with: what the steps
	// before the wait decided. Set while the run waits.
	WaitContext map[string]any `json:"waitContext,omitempty"`
	// WaitDeadline is when a waiting run stops waiting for its signal and
	// fails. It is set on single-run responses while the run waits at a step
	// with a time limit; list rows do not carry it.
	WaitDeadline *time.Time `json:"waitDeadline,omitempty"`
	// Tier is where the run's rule came from (company, tenant or platform)
	// and RevisionNumber the company revision it runs (0 for a template).
	Tier           string     `json:"tier,omitempty"`
	RevisionNumber int        `json:"revisionNumber,omitempty"`
	StepIndex      int        `json:"stepIndex"`
	StartedBy      string     `json:"startedBy,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	CompletedAt    *time.Time `json:"completedAt,omitempty"`
}

type StartLogicProcessRequest struct {
	Input          map[string]any `json:"input"`
	IdempotencyKey string         `json:"idempotencyKey,omitempty"`
	Async          bool           `json:"async"`
}

// SignalLogicProcessRequest answers the wait step a run is paused on.
type SignalLogicProcessRequest struct {
	// SignalName is the signal the run waits for (its waitSignalName).
	SignalName string `json:"signalName"`
	// WaitNodeID, when set, is the wait step the caller answers (the run's
	// waitNodeId). A run that has moved on to another step rejects the signal.
	WaitNodeID string         `json:"waitNodeId,omitempty"`
	Payload    map[string]any `json:"payload"`
}

type ListLogicExecutionsResponse struct {
	Executions []LogicExecution `json:"executions"`
}

// ProcessRunRecord is the stored process-run row the runner works on.
type ProcessRunRecord = wftypes.ProcessRunRecord
