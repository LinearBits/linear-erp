package types

import (
	"encoding/json"
	"errors"
	"time"
)

// Execution modes record how a run started. A test run is started from the
// studio, may run a disabled draft and is kept out of production history; a
// retried test run stays a test run.
const (
	ExecutionModeManual   = "manual"
	ExecutionModeTest     = "test"
	ExecutionModeSchedule = "schedule"
	ExecutionModeEvent    = "event"
	ExecutionModeWebhook  = "webhook"
	ExecutionModeRetry    = "retry"
)

// ExecutionModes lists every stored mode, for request validation.
var ExecutionModes = []string{
	ExecutionModeManual, ExecutionModeTest, ExecutionModeSchedule,
	ExecutionModeEvent, ExecutionModeWebhook, ExecutionModeRetry,
}

// IdempotencyParam is the reserved run parameter that carries a start's
// idempotency key. Entry points set it (from an Idempotency-Key header, a
// platform delivery id or a caller's dedupe key); the run service derives the
// execution id from it and never stores it with the run's parameters.
const IdempotencyParam = "_idempotency_key"

// TestTriggerParam is the reserved run parameter of a studio test run that
// stands a sample in for the trigger: {"kind": TriggerKind*, ...} with the
// event type, record id and payload of an ERP event, the method, path,
// headers and body of a webhook call, the sender, subject and message of an
// email, or the tick of a schedule. It is taken out of the parameters before
// the run starts and ignored on any run that is not a test run.
const TestTriggerParam = "_test_trigger"

// Trigger kinds name the payload a run was started with.
const (
	TriggerKindERPEvent = "erp_event"
	TriggerKindHTTP     = "http"
	TriggerKindSchedule = "schedule"
	// TriggerKindRecord is the record somebody started the run for, as it was
	// then.
	TriggerKindRecord = "record"
)

// Errors recorded on a run that ended without its executor reporting an outcome.
const (
	// ErrorRunInterrupted: the process stopped (deploy, crash) mid-run.
	ErrorRunInterrupted = "run interrupted: the server stopped before the run finished; retry it to run again"
	// ErrorRunOverran: the run ignored its time limit and never reported back.
	ErrorRunOverran = "run exceeded its time limit without stopping and was marked as failed"
)

// ScheduleTimezone returns the IANA timezone set on the first scheduled
// trigger node ("" when the schedule uses the company timezone).
func ScheduleTimezone(nodes []Node) string {
	return FirstInputString(nodes, "receive-scheduled-trigger", "timezone")
}

// ErrExecutionExists is returned by CreateExecution when the execution id or
// the idempotency key is already taken in the tenant/company.
var ErrExecutionExists = errors.New("workflow execution already exists")

// RunInput is what a run started with, stored in
// workflow_executions.input_params so a retry can replay it. It is never
// serialized to clients as is: Parameters are redacted first and the trigger
// payload stays sealed.
type RunInput struct {
	// Parameters are the caller-supplied run parameters.
	Parameters map[string]any `json:"parameters,omitempty"`
	// TriggerKind names the payload sealed in Trigger (TriggerKind*).
	TriggerKind string `json:"triggerKind,omitempty"`
	// Trigger is the trigger payload JSON, encrypted with the company key.
	Trigger string `json:"trigger,omitempty"`
	// StartedBy is the signed-in user who started the run ("" for automated runs).
	StartedBy string `json:"startedBy,omitempty"`
	// ActingAs is the principal the run's ERP nodes are authorised as:
	// "user:<id>", "owner:<id>" or "role:<name>".
	ActingAs string `json:"actingAs,omitempty"`
	// EventTrigger is the ERP event of a run delivered through the event
	// trigger queue, stored under EventTriggerInputKey. The row is the durable
	// copy of the event until a worker runs it, so the payload is kept as
	// delivered, not sealed in Trigger. Its presence is what makes a row a
	// queue row.
	EventTrigger json.RawMessage `json:"_erp_event_trigger,omitempty"`
	// EventOrigin is the trigger chain a queued event run continues, stored
	// under the key domain events carry it in (events.WorkflowOriginPayloadKey).
	EventOrigin *EventOrigin `json:"_workflow_origin,omitempty"`
}

// EventTriggerInputKey is the input_params key that marks a run of the ERP
// event trigger queue. The queue's claim and recovery statements and the
// partial indexes of migration 000111 select rows by it.
const EventTriggerInputKey = "_erp_event_trigger"

// EventOrigin records which workflow an event-triggered run belongs to and how
// many event-triggered hops deep it is.
type EventOrigin struct {
	WorkflowID string `json:"workflow_id"`
	Depth      int    `json:"depth"`
}

// Queued reports whether the run was delivered through the ERP event trigger
// queue. Such a run is started, recovered and retried by the queue, not by the
// reservation rules of the other start paths.
func (in *RunInput) Queued() bool {
	return in != nil && len(in.EventTrigger) > 0
}

// ExecutionListFilter narrows and pages the run history.
type ExecutionListFilter struct {
	WorkflowID string
	// Status and Mode match exactly when set.
	Status string
	Mode   string
	// IncludeTest keeps test runs in the result; they are hidden by default.
	// It is implied when Mode is ExecutionModeTest.
	IncludeTest bool
	// EntityType narrows the list to the runs about records of that type and,
	// with EntityID, about that one record.
	EntityType string
	EntityID   string
	// Trigger narrows the list to the runs of workflows that start on it (an
	// event name, `manual`, `scheduled`): where the studio finds a recent
	// record of an event to show its fields.
	Trigger string
	// After, when set, returns the runs listed after that run (keyset paging):
	// Page is ignored and the total is not counted.
	After *ExecutionPosition
	Page  int
	Size  int
}

// ExecutionPosition identifies a run in the newest-first list order.
type ExecutionPosition struct {
	CreatedAt time.Time
	ID        string
}

// ExecutionPage is one page of run history plus the total matching the filter.
type ExecutionPage struct {
	Executions []WorkflowExecution
	// Total counts every matching run; -1 when it was not counted (keyset pages).
	Total int
	// Next is the position to ask for the following page from; nil on the last page.
	Next *ExecutionPosition
}

// SchedulePreview is the outcome of evaluating a schedule: when it next runs.
type SchedulePreview struct {
	ScheduleExpression string      `json:"scheduleExpression"`
	Timezone           string      `json:"timezone"`
	NextRuns           []time.Time `json:"nextRuns"`
}

// SchedulePreviewRequest is the body of POST /workflows/schedule/preview.
// Timezone falls back to the company timezone, then UTC. Count defaults to 5.
type SchedulePreviewRequest struct {
	ScheduleExpression string `json:"scheduleExpression"`
	Timezone           string `json:"timezone,omitempty"`
	Count              int    `json:"count,omitempty"`
}

// WorkflowSchedule is the live schedule of a saved workflow.
type WorkflowSchedule struct {
	WorkflowID         string     `json:"workflowId"`
	ScheduleExpression string     `json:"scheduleExpression"`
	Timezone           string     `json:"timezone"`
	Active             bool       `json:"active"`
	LastRunAt          *time.Time `json:"lastRunAt,omitempty"`
	NextRunAt          *time.Time `json:"nextRunAt,omitempty"`
}
