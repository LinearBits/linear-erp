package types

import (
	"encoding/json"
	"time"
)

// ProcessRunCheckpoint is the engine state a durable process run carries
// between claims, so whichever worker resumes it continues exactly where the
// previous one stopped.
type ProcessRunCheckpoint struct {
	// Nodes and Edges are the graph the run started on. A rule republished
	// while the run is waiting or queued does not change what the run executes.
	Nodes []Node `json:"nodes,omitempty"`
	Edges []Edge `json:"edges,omitempty"`
	// WorkflowID is the logic workflow the graph came from ("" when the graph
	// is an inherited template).
	WorkflowID string `json:"workflowId,omitempty"`
	// Tier is where the graph comes from: company (a published revision),
	// tenant or platform (an inherited template).
	Tier string `json:"tier,omitempty"`
	// RevisionID is the published revision the graph was resolved from ("" for
	// an inherited template). The graph's decision-table nodes name their
	// tables inside that revision, which never changes. Tier and RevisionID
	// are what the run's trace and its execution record say it ran.
	RevisionID string `json:"revisionId,omitempty"`
	// RevisionNumber is that revision's number (0 for an inherited template):
	// what a record the run decided stores as the rule's revision.
	RevisionNumber int `json:"revisionNumber,omitempty"`
	// Tables are the decision tables (JDM documents) the run started on, keyed
	// by the reference its decision-table nodes carry, for the references that
	// do not name a revision: an inherited template table can be replaced
	// while the run waits, so the run keeps the copy it started with.
	Tables map[string]json.RawMessage `json:"tables,omitempty"`
	// UnavailableTables are the references of that kind the rule could not
	// serve when the run started, with the reason. They stay unavailable to
	// the run: a table published while it waits is not the one it started on.
	UnavailableTables map[string]string `json:"unavailableTables,omitempty"`
	// Skipped lists the nodes whose branch was not taken.
	Skipped []string `json:"skipped,omitempty"`
	// Reclaims counts consecutive stale-lease reclaims with no node completed
	// in between; a run that keeps killing its worker is failed, not retried
	// forever.
	Reclaims int `json:"reclaims,omitempty"`
	// DecisionKept reports that what the run decided before its last wait is
	// among the rule's decisions already: what follows is the answer it waited
	// for.
	DecisionKept bool `json:"decisionKept,omitempty"`
	// WaitContext is the context the wait node paused with. It becomes that
	// node's output only when the awaited signal arrives.
	WaitContext map[string]any `json:"waitContext,omitempty"`
	// WaitDeadline is when a waiting run stops waiting for its signal and
	// fails; nil waits without limit.
	WaitDeadline *time.Time `json:"waitDeadline,omitempty"`
}

// ProcessRunRecord is one durable process run as it is stored: the row the
// runner reads, changes and writes back. The runner and the store share this
// one type, so a field cannot be lost on the way between them.
type ProcessRunRecord struct {
	ID             string
	LogicKey       string
	Status         string
	IdempotencyKey string
	Input          map[string]any
	Output         map[string]any
	Error          string
	Trace          map[string]any
	WaitNodeID     string
	WaitSignalName string
	StepIndex      int
	NodeOutputs    map[string]map[string]any
	// Checkpoint is the engine state needed to resume the run.
	Checkpoint ProcessRunCheckpoint
	// StartedBy is the user who started the run ("" when the system did).
	StartedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	CompletedAt *time.Time
}

// ProcessRunStep is what one completed node adds to a run's stored state:
// its output, under its node id, and its entry in the trace's steps.
type ProcessRunStep struct {
	NodeID  string
	Outputs map[string]any
	Trace   map[string]any
}

// ProcessRunPosition identifies a run in the newest-first list order.
type ProcessRunPosition struct {
	CreatedAt time.Time
	ID        string
}

// ProcessRunFilter selects one page of process runs, newest first.
type ProcessRunFilter struct {
	// LogicKey and Status narrow the list when non-empty.
	LogicKey string
	Status   string
	// Before, when set, returns only the runs listed after that position.
	Before *ProcessRunPosition
	// Limit is the page size. It must be positive: the caller bounds it, the
	// store binds it as given.
	Limit int
}
