package types

import (
	"context"
	"strings"
	"time"
)

// ProcessRunStaleLease is the age after which an interrupted running process can be reclaimed.
const ProcessRunStaleLease = 5 * time.Minute

// Position holds node canvas coordinates.
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Parameter describes a node input or output port (and, for inputs, may carry a
// statically-configured Value). Mirrors the Parameter type in workflow.ts.
type Parameter struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Value       any    `json:"value,omitempty"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Hidden      bool   `json:"hidden,omitempty"`
	Repeated    bool   `json:"repeated,omitempty"`
}

// Node is a single node in a workflow graph. Mirrors the Node type in workflow.ts.
type Node struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Type         string            `json:"type"`
	Description  string            `json:"description,omitempty"`
	Icon         string            `json:"icon,omitempty"`
	Position     Position          `json:"position"`
	Inputs       []Parameter       `json:"inputs"`
	Outputs      []Parameter       `json:"outputs"`
	CredentialID string            `json:"credentialId,omitempty"`
	Metadata     map[string]string `json:"metadata,omitempty"`
	// Data is the canvas editor's presentation state (step title, notes,
	// colour, field drafts). It round-trips with the graph so a saved workflow
	// reopens as it was designed; the executor never reads it.
	Data map[string]any `json:"data,omitempty"`
}

// Edge connects one node's output to another node's input. Mirrors Edge in workflow.ts.
type Edge struct {
	// ID and Label are canvas presentation fields (stable edge identity and
	// branch caption). Routing only uses Source/Target/SourceOutput/TargetInput.
	ID           string `json:"id,omitempty"`
	Source       string `json:"source"`
	Target       string `json:"target"`
	SourceOutput string `json:"sourceOutput"`
	TargetInput  string `json:"targetInput"`
	Label        string `json:"label,omitempty"`
}

// WorkflowGraph is the persisted payload stored in the workflows.data JSONB column.
// Tags, status, and representation ride alongside nodes/edges (CANVAS_STUDIO_DATA_MODEL §3.1).
// View and UpdatedBy are document state, not definition: Workflow.Graph leaves
// them out and only Workflow.Document carries them.
type WorkflowGraph struct {
	Nodes          []Node         `json:"nodes"`
	Edges          []Edge         `json:"edges"`
	Tags           []string       `json:"tags,omitempty"`
	Status         string         `json:"status,omitempty"`
	Representation string         `json:"representation,omitempty"`
	View           map[string]any `json:"view,omitempty"`
	UpdatedBy      string         `json:"updatedBy,omitempty"`
}

// Workflow is the top-level workflow record. The graph (Nodes/Edges) is stored
// in the data JSONB column and surfaced inline for the canvas.
type Workflow struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Trigger     string `json:"trigger"`
	Runtime     string `json:"runtime,omitempty"`
	Enabled     bool   `json:"enabled"`
	Nodes       []Node `json:"nodes"`
	Edges       []Edge `json:"edges"`

	// Logic Engine fields (workflows.kind = 'logic').
	Kind        string `json:"kind,omitempty"`
	LogicKey    string `json:"logicKey,omitempty"`
	LogicStatus string `json:"logicStatus,omitempty"`

	// Canvas Studio document fields, stored in the data JSONB.
	Status                  string   `json:"status,omitempty"`                  // draft|published|archived
	DraftStatus             string   `json:"draftStatus,omitempty"`             // draft|published
	Tags                    []string `json:"tags,omitempty"`                    // tag-filtering & palette grouping
	Representation          string   `json:"representation,omitempty"`          // graph|table_only|process|hybrid
	PublishedRevisionID     string   `json:"publishedRevisionId,omitempty"`     // current published revision id
	PublishedRevisionNumber int      `json:"publishedRevisionNumber,omitempty"` // monotonic revision number of live snapshot
	HasUnpublishedChanges   bool     `json:"hasUnpublishedChanges,omitempty"`   // draft differs from published snapshot
	PendingRevisionID       string   `json:"pendingRevisionId,omitempty"`       // revision awaiting approval when gate is on

	// View is the canvas editor's own state for the document (viewport, layout
	// preferences). It round-trips untouched and is never read by the backend.
	View map[string]any `json:"view,omitempty"`

	// Scope (never serialized to the canvas; populated from context).
	TenantID  string `json:"-"`
	CompanyID string `json:"-"`

	// CreatedBy is the owning user (always set). Automated runs act with the
	// owner's permissions; "private" visibility limits the workflow to its
	// owner, collaborators and admins.
	CreatedBy string `json:"createdBy,omitempty"`
	// UpdatedBy is the user behind the last write; a version conflict reports it.
	UpdatedBy string `json:"updatedBy,omitempty"`
	// Template lineage is set only by internal template instantiation and
	// persisted with the initial workflow insert.
	TemplateKey              string `json:"-"`
	SourcePlatformTemplateID string `json:"-"`
	SourceTenantTemplateID   string `json:"-"`
	SourceTemplateVersion    int    `json:"-"`

	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
	ExpectedUpdatedAt *time.Time `json:"-"`

	// StepsVersion is StepsVersion of the workflow's steps, filled when the
	// workflow is read (GetWorkflow); a run compares its own with it.
	StepsVersion string `json:"stepsVersion,omitempty"`

	// Issues are the warnings save validation has about the definition. They
	// are filled only in the answer to a save (create or update) and are
	// never stored: a workflow that is read back carries none.
	Issues []GraphIssue `json:"issues,omitempty"`

	// CanChange and CanShare say what the person reading the workflow may do
	// with it: change it (steps, on/off, delete) and decide who it is shared
	// with. The API fills them for its caller; they are never stored, and a
	// workflow read inside the server carries none.
	CanChange *bool `json:"canChange,omitempty"`
	CanShare  *bool `json:"canShare,omitempty"`
}

// CallerDescriber fills what the server knows about a workflow for the person
// reading it (Workflow.CanChange, CanShare and the warnings only the server
// can find). The HTTP handlers call it on the answer of a read, a save and an
// install when the service behind them offers it.
type CallerDescriber interface {
	DescribeForCaller(ctx context.Context, wf *Workflow)
}

// DescribeForCaller runs svc's CallerDescriber on wf, when svc is one.
func DescribeForCaller(ctx context.Context, svc any, wf *Workflow) {
	if describer, ok := svc.(CallerDescriber); ok && wf != nil {
		describer.DescribeForCaller(ctx, wf)
	}
}

// IsTableOnly reports a decision-table projection. These ids are not persisted
// workflows and must not be executed, shared, or edited through workflow APIs.
func (w *Workflow) IsTableOnly() bool {
	if w == nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(w.Representation), "table_only")
}

// Graph returns the workflow definition: what a run executes, what the
// definition hash covers and what a revision snapshots.
func (w *Workflow) Graph() WorkflowGraph {
	return WorkflowGraph{
		Nodes:          w.Nodes,
		Edges:          w.Edges,
		Tags:           w.Tags,
		Status:         w.Status,
		Representation: w.Representation,
	}
}

// Document returns the envelope persisted in workflows.data: the definition
// plus the canvas view and the last editor.
func (w *Workflow) Document() WorkflowGraph {
	g := w.Graph()
	g.View = w.View
	g.UpdatedBy = w.UpdatedBy
	return g
}

// ApplyGraph copies graph nodes/edges and optional metadata onto the workflow.
func (w *Workflow) ApplyGraph(g WorkflowGraph) {
	w.Nodes = g.Nodes
	w.Edges = g.Edges
	if g.Tags != nil {
		w.Tags = g.Tags
	}
	if g.Status != "" {
		w.Status = g.Status
	}
	if g.Representation != "" {
		w.Representation = g.Representation
	}
	if g.View != nil {
		w.View = g.View
	}
	if g.UpdatedBy != "" {
		w.UpdatedBy = g.UpdatedBy
	}
}

// Execution status constants (mirror WorkflowExecutionStatus in workflow.ts).
const (
	StatusIdle      = "idle"
	StatusSubmitted = "submitted"
	StatusExecuting = "executing"
	StatusCompleted = "completed"
	StatusError     = "error"
	StatusCancelled = "cancelled"
	StatusPaused    = "paused"
	StatusExhausted = "exhausted"
	StatusSkipped   = "skipped"
	StatusPending   = "pending"
)

// RecordNameKeys are the fields of an ERP event's record that name it, most
// telling first: its name, then its number, then what it is about.
var RecordNameKeys = []string{
	"name", "full_name", "employee_name", "title", "number", "order_number", "invoice_number",
	"quotation_number", "adjustment_number", "run_number", "payment_number", "sale_number", "return_number",
	"session_number", "transfer_number", "count_number", "receipt_number", "request_number", "quote_number",
	"journal_number", "assembly_number", "batch_number", "document_number", "ticket_number", "reference",
	"account_name", "subject", "file_name", "product_name", "description",
}

// Trigger constants (mirror WorkflowTrigger in workflow.ts).
const (
	TriggerManual    = "manual"
	TriggerHTTPHook  = "http_webhook"
	TriggerScheduled = "scheduled"
)

// NodeExecution is the per-node result captured during a workflow run. Mirrors
// the NodeExecution type in workflow.ts.
type NodeExecution struct {
	NodeID     string         `json:"nodeId"`
	Status     string         `json:"status"`
	Error      string         `json:"error,omitempty"`
	Inputs     map[string]any `json:"inputs,omitempty"`
	Outputs    map[string]any `json:"outputs,omitempty"`
	Usage      int            `json:"usage"`
	StartedAt  *time.Time     `json:"startedAt,omitempty"`
	EndedAt    *time.Time     `json:"endedAt,omitempty"`
	DurationMs int64          `json:"durationMs,omitempty"`
	// Items holds per-item payloads when the node runs in item-array mode.
	Items []ExecutionItem `json:"items,omitempty"`
	// ErrorCode is the stable, machine-readable form of Error (NodeErr*
	// constants) and ErrorParams carries its values, so a client can render a
	// localized message instead of the English Error text.
	ErrorCode   string         `json:"errorCode,omitempty"`
	ErrorParams map[string]any `json:"errorParams,omitempty"`
	// SkipReason says why a skipped node did not run (Skip* constants).
	SkipReason string `json:"skipReason,omitempty"`
	// Attempt counts how many times the node was executed in this run; it is
	// absent for nodes that never started.
	Attempt int `json:"attempt,omitempty"`
	// Warnings are things the node got through that its author should know
	// about (a template that read a field the record does not have).
	Warnings []NodeWarning `json:"warnings,omitempty"`
	// ReusedFrom is the execution this result was carried over from: a retry
	// "from the failed step" keeps the steps that had completed instead of
	// running them again.
	ReusedFrom string `json:"reusedFrom,omitempty"`
}

// ExecutionItem is one data item passed between nodes in item-array execution mode.
type ExecutionItem struct {
	JSON       map[string]any `json:"json,omitempty"`
	Binary     map[string]any `json:"binary,omitempty"`
	PairedItem *PairedItem    `json:"pairedItem,omitempty"`
}

// PairedItem links an output item back to its source item index.
type PairedItem struct {
	Item  int `json:"item"`
	Input int `json:"input,omitempty"`
}

// WorkflowExecution is a single run of a workflow. Mirrors the WorkflowExecution
// type in workflow.ts (definition snapshot uses the local WorkflowGraph).
type WorkflowExecution struct {
	ID             string          `json:"id"`
	WorkflowID     string          `json:"workflowId"`
	WorkflowName   string          `json:"workflowName,omitempty"`
	Status         string          `json:"status"`
	Error          string          `json:"error,omitempty"`
	NodeExecutions []NodeExecution `json:"nodeExecutions"`

	// Results holds what the nodes of the run produced, by node id: the values
	// the nodes after them received. NodeExecutions is the run's record, in
	// which secrets are masked, so whoever answers with a node's result (the
	// reply of a webhook run, the output of a rule evaluation) reads it through
	// Result instead. Only the execution a run hands back carries them: they
	// are never serialized, stored or broadcast, and a run read back has none.
	Results map[string]map[string]any `json:"-"`

	Definition *WorkflowGraph `json:"workflowDefinition,omitempty"`
	// WorkflowVersion is the save of the workflow the run executed: its
	// updatedAt when the run started (RFC 3339), the same token the designer
	// saves with.
	WorkflowVersion string `json:"workflowVersion,omitempty"`
	// StepsVersion is StepsVersion of the steps the run executed (its
	// Definition), filled when a run is read. Equal to the workflow's
	// StepsVersion, the run used the steps the workflow has now; a rename, a
	// tag or turning the workflow on or off does not change it.
	StepsVersion   string `json:"stepsVersion,omitempty"`
	RuntimeVersion string `json:"runtimeVersion,omitempty"`
	Usage          int    `json:"usage,omitempty"`

	StartedAt *time.Time `json:"startedAt,omitempty"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`

	// Mode is how the run started (ExecutionMode*); RetryOf is the execution this run
	// retries; DeduplicationKey is the trigger's idempotency key.
	Mode             string `json:"mode"`
	RetryOf          string `json:"retryOf,omitempty"`
	DeduplicationKey string `json:"deduplicationKey,omitempty"`
	// Input is what the run started with; a retry replays it. TriggerKind,
	// Parameters, StartedBy and ActingAs are its client-safe view, filled when
	// a single run is read.
	Input       *RunInput      `json:"-"`
	TriggerKind string         `json:"triggerKind,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
	StartedBy   string         `json:"startedBy,omitempty"`
	ActingAs    string         `json:"actingAs,omitempty"`

	// EntityType and EntityID name the ERP record the run is about: the record
	// of the event that started it, or the record a manual run was started
	// from. Stored so a record page can list its runs; empty for other runs.
	EntityType string `json:"entityType,omitempty"`
	EntityID   string `json:"entityId,omitempty"`
	// EntityName is how the run's event named its record ("PO-000012",
	// "Mai Employee"): RecordNameKeys read from the event payload.
	EntityName string `json:"entityName,omitempty"`
	// DataHidden says that step data was withheld from the person reading the
	// run because of their own permissions: "record" (they may not view the
	// record the run is about: no step data at all) or "pay" (pay, bank and
	// tax fields were left out). DataHiddenReason is the sentence for them.
	// Filled when a run is read for a caller; never stored.
	DataHidden       string `json:"dataHidden,omitempty"`
	DataHiddenReason string `json:"dataHiddenReason,omitempty"`
	// WorkflowTrigger is the workflow's trigger when the run is read (the
	// event it starts on, `manual`, `scheduled`, ...): what a run list says
	// started it.
	WorkflowTrigger string `json:"workflowTrigger,omitempty"`

	// Scope (never serialized; populated from context).
	TenantID  string `json:"-"`
	CompanyID string `json:"-"`

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Result returns what a node of this run produced: its real outputs when e is
// the execution the run handed back, and what the node's record shows, with
// secrets masked, when e was read back from the store.
func (e *WorkflowExecution) Result(node NodeExecution) map[string]any {
	if outputs, held := e.Results[node.NodeID]; held {
		return outputs
	}
	return node.Outputs
}

// WorkflowTemplate is a reusable starter graph that seeds a new workflow.
// Mirrors the WorkflowTemplate type in workflow.ts.
type WorkflowTemplate struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Icon        string   `json:"icon,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Trigger     string   `json:"trigger,omitempty"`
	Nodes       []Node   `json:"nodes"`
	Edges       []Edge   `json:"edges"`
	// View is the canvas view saved with the template; instantiation copies it.
	View map[string]any `json:"view,omitempty"`
	// Builtin marks a template shipped with the platform rather than saved by
	// a company; ids do not tell them apart.
	Builtin bool `json:"builtin,omitempty"`
	// Settings are the values a built-in template asks for before a workflow
	// is made from it; the graph above holds their defaults.
	Settings []TemplateSetting `json:"settings,omitempty"`
	// SettingTexts are the texts that change with the settings.
	SettingTexts *TemplateTexts `json:"settingTexts,omitempty"`

	TenantID  string `json:"-"`
	CompanyID string `json:"-"`

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// TemplateSetting is one value to choose before a workflow is made from a
// built-in template: an amount, a count, a percent, a number of days, an hour
// or an approver role. Min and Max bound the numbers.
type TemplateSetting struct {
	Key     string  `json:"key"`
	Label   string  `json:"label"`
	Help    string  `json:"help,omitempty"`
	Kind    string  `json:"kind"`
	Default string  `json:"default"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
}

// TemplateTexts are a template's description and step names (by step id) with
// [[key]] where a setting's value goes.
type TemplateTexts struct {
	Description string            `json:"description,omitempty"`
	Steps       map[string]string `json:"steps,omitempty"`
	// Roles names the setting that picks who a step addresses, by step id.
	Roles map[string]string `json:"roles,omitempty"`
}

// Graph returns the template's nodes, edges and view as a WorkflowGraph for persistence.
func (t *WorkflowTemplate) Graph() WorkflowGraph {
	return WorkflowGraph{Nodes: t.Nodes, Edges: t.Edges, View: t.View}
}
