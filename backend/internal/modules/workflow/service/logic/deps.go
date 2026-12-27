package logic

import (
	"context"
	"encoding/json"
	"time"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

// CatalogEntry is the catalog metadata needed for orchestration.
type CatalogEntry struct {
	Title          string
	Kind           string
	Representation string
	// MayBeSilent marks a rule that may have nothing to say: an evaluation in
	// which no row matched is a good one.
	MayBeSilent bool
	// Example marks a rule whose standard version nobody acts on.
	Example bool
	// RecordOf is the record a decision about input is kept with, empty when
	// the input names none.
	RecordOf func(input map[string]any) (entity, id string)
}

// Repository is the persistence surface for logic execution orchestration.
type Repository interface {
	// GetDecisionTableJDM loads the draft JDM of a company decision table.
	GetDecisionTableJDM(ctx context.Context, id string) ([]byte, error)
	CreateLogicExecution(ctx context.Context, ex *LogicExecution) error
	ListLogicExecutions(ctx context.Context, logicKey string, limit int) ([]LogicExecution, error)
	ListRecordDecisions(ctx context.Context, entityType, entityID string, limit int) ([]LogicExecution, error)
	GetLogicExecution(ctx context.Context, id string) (*LogicExecution, error)
	CreateLogicProcessRun(ctx context.Context, run *ProcessRunRecord) error
	GetLogicProcessRun(ctx context.Context, id string) (*ProcessRunRecord, error)
	// GetLogicProcessRunForUpdate fetches a process run row with SELECT … FOR UPDATE.
	// It must be called from within a transaction context (i.e. a context carrying
	// an active pgx.Tx injected by WithTx / TxManager.WithTx).
	GetLogicProcessRunForUpdate(ctx context.Context, id string) (*ProcessRunRecord, error)
	FindLogicProcessRunByIdempotency(ctx context.Context, logicKey, idempotencyKey string) (*ProcessRunRecord, error)
	UpdateLogicProcessRun(ctx context.Context, run *ProcessRunRecord) error
	UpdateClaimedLogicProcessRun(ctx context.Context, run *ProcessRunRecord, expectedUpdatedAt time.Time) (bool, error)
	HeartbeatLogicProcessRun(ctx context.Context, id string, expectedUpdatedAt, nextUpdatedAt time.Time) (bool, error)
	// CheckpointLogicProcessRun saves the step a run just completed (and the
	// run's step index and progress) while the run is still running with
	// updated_at == expectedUpdatedAt; false means it was reclaimed.
	CheckpointLogicProcessRun(ctx context.Context, run *ProcessRunRecord, expectedUpdatedAt time.Time, step wftypes.ProcessRunStep) (bool, error)
	// ListLogicProcessRuns returns one newest-first page of runs without their
	// node outputs or checkpoint.
	ListLogicProcessRuns(ctx context.Context, filter wftypes.ProcessRunFilter) ([]ProcessRunRecord, error)
}

// RevisionStore is the part of coderevision.Store the rule lifecycle uses:
// immutable snapshots, their approval state and the published pointer.
type RevisionStore interface {
	SubmitForApproval(ctx context.Context, resourceType, resourceID string, content any, summary string) (*coderevision.Revision, error)
	Approve(ctx context.Context, revisionID string) (*coderevision.Revision, error)
	PublishOwn(ctx context.Context, revisionID string) (*coderevision.Revision, error)
	Reject(ctx context.Context, revisionID, reason string) (*coderevision.Revision, error)
	Withdraw(ctx context.Context, revisionID, reason string) (*coderevision.Revision, error)
	RequestLiveRestore(ctx context.Context, sourceRevisionID, summary string) (*coderevision.Revision, error)
	GetScoped(ctx context.Context, id string) (*coderevision.Revision, error)
	List(ctx context.Context, resourceType, resourceID string, limit int) ([]coderevision.Revision, error)
	ListPending(ctx context.Context, resourceType string, limit int) ([]coderevision.Revision, error)
	PublishedRef(ctx context.Context, resourceType, resourceID string) (coderevision.PublishedRef, bool, error)
	ListPublishedRefs(ctx context.Context, resourceType string) (map[string]coderevision.PublishedRef, error)
	PendingRevisionID(ctx context.Context, resourceType, resourceID string) (string, error)
	FindPublishedContaining(ctx context.Context, resourceType string, fragment json.RawMessage) (coderevision.PublishedRef, bool, error)
	LockResource(ctx context.Context, resourceType, resourceID string) error
	Retire(ctx context.Context, resourceType, resourceID string, opts coderevision.RetireOptions) (coderevision.Retirement, error)
	RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error
}

// DraftStore is the draft side of a company rule: the workflows row that holds
// the graph and the decision_tables rows. The lifecycle writes it only when a
// revision is restored for editing; publishing never touches draft content.
type DraftStore interface {
	GetLogicWorkflow(ctx context.Context, logicKey string) (*wftypes.Workflow, error)
	UpsertLogicWorkflow(ctx context.Context, logicKey string, graph wftypes.WorkflowGraph, name string) (*wftypes.Workflow, error)
	DeleteLogicWorkflow(ctx context.Context, logicKey string) error
	ListDecisionTables(ctx context.Context, logicKey string) ([]decisiontable.DecisionTable, error)
	RestoreDecisionTable(ctx context.Context, dt *decisiontable.DecisionTable) error
	DeleteDecisionTable(ctx context.Context, id string) error
	MarkDecisionTablesPublished(ctx context.Context, revisionID string, contentByID map[string]json.RawMessage) error
}

// Hooks are workflow-root callbacks and stores not yet extracted from the module.
type Hooks struct {
	CatalogEntryByKey func(key string) *CatalogEntry
	ErrNotFound       func() error

	ValidateLogicInput  func(logicKey string, input map[string]any) error
	ValidateLogicOutput func(logicKey string, output map[string]any) error
	CatalogUsesGraph    func(logicKey string) bool

	// DraftBundle resolves what the editor works on: the company draft, else
	// the tenant template, else the platform template.
	DraftBundle func(ctx context.Context, logicKey string) (*workflowbundle.Bundle, error)
	// InheritedBundle resolves the tenant → platform template and ignores the
	// company draft.
	InheritedBundle func(ctx context.Context, logicKey string) (*workflowbundle.Bundle, error)
	// Describe fills in what people read about a rule beside its content: when
	// it is asked, what its table reads, what its steps do.
	Describe func(ctx context.Context, bundle *workflowbundle.Bundle)
	// ExecuteGraph runs the graph of a resolved source and reports its result.
	ExecuteGraph func(ctx context.Context, logicKey string, src *Source, input map[string]any) *SimulateLogicResponse

	// EnsureCompanyOverride materializes the company draft from the inherited
	// template when the company has none yet.
	EnsureCompanyOverride func(ctx context.Context, logicKey string) error
	// ValidateForPublish runs the publish checks and returns a
	// lifecycle.PublishValidationError when one fails.
	ValidateForPublish func(ctx context.Context, logicKey string, bundle *workflowbundle.Bundle) error
	// ApprovalGateEnabled reports whether the tenant requires a second
	// approver before a revision goes live.
	ApprovalGateEnabled func(ctx context.Context) bool

	Revisions RevisionStore
	Drafts    DraftStore

	// PrepareLogicGraphExecution serves the process runner, which walks the
	// graph itself.
	PrepareLogicGraphExecution func(wf *wftypes.Workflow, logicKey string, input map[string]any)
	EnqueueAsyncProcessRun     func(ctx context.Context, runID string)
	// EnvForContext is the node environment of a process run. Its
	// decision-table loader is GraphTableJDM: the nodes of a resolved graph
	// carry resolved table references. The runner narrows it to the tables
	// the run started on (withPinnedTables).
	EnvForContext func(ctx context.Context) nodes.Env

	// WithTx runs fn inside a database transaction and injects the tx-carrying
	// context so that repository calls inside fn join the same transaction.
	// Required: process Advance, Signal and Cancel lock the run row with it.
	WithTx func(ctx context.Context, fn func(txCtx context.Context) error) error
}

// Service orchestrates logic key evaluation, the publish lifecycle of company
// rules and long-running process graphs.
type Service struct {
	repo        Repository
	hooks       Hooks
	snapshots   *snapshotCache
	sourceCache *sourceCache
	auditWriter *asyncAuditWriter
}

// NewService wires logic orchestration over repository and host hooks.
func NewService(repo Repository, hooks Hooks) *Service {
	return &Service{repo: repo, hooks: hooks, snapshots: newSnapshotCache(snapshotCacheSize)}
}

// EnableCrossRequestCache enables the bounded in-process TTL cache for
// production rule definitions and published workflow tables, invalidated
// automatically on every rulecache.Forget call. Call Close on shutdown.
func (s *Service) EnableCrossRequestCache(ttl time.Duration) {
	if s == nil {
		return
	}
	if s.sourceCache != nil {
		s.sourceCache.close()
	}
	s.sourceCache = newSourceCache(ttl, defaultSourceCacheMax)
}

// EnableAsyncAudit offloads logic_executions audit inserts off the hot
// evaluation path onto a bounded background batch writer. Call Close on
// shutdown to flush buffered rows.
func (s *Service) EnableAsyncAudit(cfg AsyncAuditConfig) {
	if s == nil {
		return
	}
	if s.auditWriter != nil {
		_ = s.auditWriter.close(context.Background())
	}
	s.auditWriter = newAsyncAuditWriter(s.repo, cfg)
}

// FlushAudit waits for all currently queued async logic execution audit rows
// to be written to the repository. No-op when async audit is not enabled.
func (s *Service) FlushAudit(ctx context.Context) error {
	if s == nil || s.auditWriter == nil {
		return nil
	}
	return s.auditWriter.flush(ctx)
}

// Close releases background caches and flushes pending async audit rows.
func (s *Service) Close(ctx context.Context) error {
	if s == nil {
		return nil
	}
	if s.sourceCache != nil {
		s.sourceCache.close()
	}
	if s.auditWriter != nil {
		return s.auditWriter.close(ctx)
	}
	return nil
}
