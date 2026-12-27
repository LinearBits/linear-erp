package workflowsvc

import (
	"context"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

// Crypto encrypts and decrypts company-scoped secrets.
type Crypto interface {
	Encrypt(plaintext, companyID string) (string, error)
}

// SecretLoader loads decrypted secret maps for executor env wiring.
type SecretLoader interface {
	SecretMap(ctx context.Context, crypto Crypto) (map[string]string, error)
}

// GraphExecutor runs workflow graphs with a caller-supplied env.
type GraphExecutor interface {
	ExecuteWithEnv(ctx context.Context, wf *wftypes.Workflow, env nodes.Env) (*wftypes.WorkflowExecution, error)
	ExecuteNodeInWorkflow(ctx context.Context, wf *wftypes.Workflow, req wfexec.ExecuteNodeRequest) (*wftypes.NodeExecution, error)
	BaseEnv() nodes.Env
}

// Repository is the persistence surface for workflow CRUD, executions, and resources.
type Repository interface {
	SecretLoader
	CountWorkflows(ctx context.Context) (int, error)
	ListWorkflows(ctx context.Context, page, size int) ([]wftypes.Workflow, error)
	ListAllWorkflowsForTriggerSync(ctx context.Context, page, size int) ([]wftypes.Workflow, error)
	GetWorkflow(ctx context.Context, id string) (*wftypes.Workflow, error)
	GetWorkflowCompanyID(ctx context.Context, id, tenantID string) (string, error)
	CreateWorkflow(ctx context.Context, w *wftypes.Workflow) error
	UpdateWorkflow(ctx context.Context, w *wftypes.Workflow) error
	SetEnabled(ctx context.Context, id string, enabled bool, expected *time.Time) (time.Time, error)
	// SetFirstPublished names the revision that a workflow without a published
	// one runs from now on. The version its editors save against stays.
	SetFirstPublished(ctx context.Context, id, revisionID string) error
	DeleteWorkflow(ctx context.Context, id string) error
	ListExecutions(ctx context.Context, filter wftypes.ExecutionListFilter) (wftypes.ExecutionPage, error)
	GetExecution(ctx context.Context, id string) (*wftypes.WorkflowExecution, error)
	GetReservedExecution(ctx context.Context, id string) (*wftypes.WorkflowExecution, error)
	CreateExecution(ctx context.Context, e *wftypes.WorkflowExecution) error
	ReclaimExecution(ctx context.Context, e *wftypes.WorkflowExecution, staleAfter time.Duration) (bool, error)
	MarkExecutionRunning(ctx context.Context, execID string, startedAt time.Time) (bool, error)
	TouchExecution(ctx context.Context, execID string) (bool, error)
	SaveExecutionProgress(ctx context.Context, execID string, nodeExecutions []wftypes.NodeExecution) (bool, error)
	// UpdateExecution and ReleaseExecution write a run's outcome and leave in
	// e the status, error, start and end time and idempotency key the run is
	// stored with: a run that was finished from outside keeps that outcome.
	UpdateExecution(ctx context.Context, e *wftypes.WorkflowExecution) error
	ReleaseExecution(ctx context.Context, e *wftypes.WorkflowExecution) error
	FailStaleExecutions(ctx context.Context, silentFor, overrunAfter time.Duration, limit int) (int, error)
	// ClaimEventTriggerExecution takes one queued ERP event run, serving
	// tenants fairly and passing over a tenant with maxPerTenant runs executing.
	ClaimEventTriggerExecution(ctx context.Context, maxPerTenant int) (*wftypes.WorkflowExecution, error)
	MarkInterruptedEventTriggers(ctx context.Context, staleBefore time.Time) (int64, error)
	// CountExecutingRuns counts the tenant's runs in progress, whatever started them.
	CountExecutingRuns(ctx context.Context, tenantID string) (int, error)

	ListSecrets(ctx context.Context) ([]Secret, error)
	GetSecret(ctx context.Context, id string) (*Secret, error)
	CreateSecret(ctx context.Context, sec *Secret, encrypted string) error
	UpdateSecret(ctx context.Context, id, name, encrypted string) error
	DeleteSecret(ctx context.Context, id string) error

	GetEndpointTrigger(ctx context.Context, workflowID string) (*WorkflowTriggerRow, error)
}

// Config wires the extracted workflow service.
type Config struct {
	Repo     Repository
	Exec     GraphExecutor
	Crypto   Crypto
	Revs     *coderevision.Store
	AsyncSem chan struct{}
	// TriggerVault seals the trigger payload stored with each run. Without
	// it runs are recorded without their payload and cannot be retried.
	TriggerVault TriggerVault
	// AsyncSem caps concurrent background runs, AsyncWg tracks every in-flight
	// run so shutdown can drain them, and Cancels maps a running execution id
	// to its context.CancelFunc. New supplies private ones when they are nil,
	// and an EnvForContext that returns the executor's base env.
	AsyncWg          *sync.WaitGroup
	Cancels          *sync.Map
	OnScheduleChange func(workflowID, tenantID, companyID, cronExpr string, remove bool)
	SyncTriggers     func(ctx context.Context, wf *wftypes.Workflow) error
	// RunInTx runs fn in one database transaction (joining an ambient one) and
	// hands it the context that carries it. A workflow row and its trigger rows
	// are written through it so they commit or roll back together.
	RunInTx       func(ctx context.Context, fn func(ctx context.Context) error) error
	EnvForContext func(ctx context.Context) nodes.Env
	// Waits keeps what parked runs wait for, and Approvals the approval
	// requests they wait for. Without Waits a run that reaches a waiting step
	// fails there; without Approvals so does one that asks for approval.
	Waits     RunWaitStore
	Approvals RunApprovals
	// RunFeed receives live run updates and finished-run events. Nil means
	// nobody is told: runs are still stored step by step.
	RunFeed  RunFeed
	NotFound error
	// MayChange reports whether the caller of ctx may change wf (what it
	// does, whether it is on, or delete it). A workflow that nobody started
	// runs with its owner's permissions, so changing one is more than the
	// workflow edit permission: see Service.mayChange. Nil allows every
	// caller the routes let through (unit tests).
	MayChange func(ctx context.Context, wf *wftypes.Workflow) error
	// NeedsApproval reports whether a change waits for a second person before
	// it runs. Nil: none does.
	NeedsApproval func(ctx context.Context) bool
	// ActorNames resolves the email and display name of a user of the
	// caller's workspace. A test run's sample event names the person who
	// runs it, as a real event names whoever caused it ({{user.name}},
	// {{user.email}}). Nil, or a failed lookup, leaves them blank.
	ActorNames func(ctx context.Context, userID string) (email, name string, err error)
	// MaxWorkflowNodes caps graph size on create/update (0 = default 500).
	MaxWorkflowNodes int
}

// Service handles workflow CRUD, execution, resources, and node catalog helpers.
type Service struct {
	cfg  Config
	runs runState
}

// New constructs a workflow service from config.
func New(cfg Config) *Service {
	if cfg.AsyncSem == nil {
		cfg.AsyncSem = make(chan struct{}, defaultAsyncRuns)
	}
	if cfg.AsyncWg == nil {
		cfg.AsyncWg = &sync.WaitGroup{}
	}
	if cfg.Cancels == nil {
		cfg.Cancels = &sync.Map{}
	}
	s := &Service{cfg: cfg}
	if s.cfg.EnvForContext == nil {
		s.cfg.EnvForContext = func(context.Context) nodes.Env { return s.BaseEnv() }
	}
	return s
}

func (s *Service) repo() Repository {
	return s.cfg.Repo
}

func (s *Service) exec() GraphExecutor {
	return s.cfg.Exec
}

func (s *Service) crypto() Crypto {
	return s.cfg.Crypto
}

func (s *Service) revs() *coderevision.Store {
	return s.cfg.Revs
}

func (s *Service) notFoundErr() error {
	return s.cfg.NotFound
}
