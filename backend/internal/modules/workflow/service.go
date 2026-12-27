package workflow

import (
	"context"
	"sync"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration"
	workflowservice "github.com/LinearBits/linear-erp/internal/modules/workflow/service"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	templatesvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/templates"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/scripting"
)

// defaultAsyncConcurrency is the maximum number of async workflow executions
// that may run simultaneously within a single process.
const defaultAsyncConcurrency = 50

// Service holds the business logic for the workflow module.
type Service struct {
	// platformSecrets are server-level credentials usable only by the tenants
	// in platformSecretTenants (the platform's own tenant).
	platformSecrets       map[string]string
	platformSecretTenants map[string]bool
	repo                  *Repository
	templates             *workflowservice.TemplateService
	logic                 *logicsvc.Service
	decisionSvcOnce       sync.Once
	decisionSvcCache      *decisiontable.Service
	templateSvcOnce       sync.Once
	templateSvcCache      *templatesvc.Service
	workflowSvcOnce       sync.Once
	workflowSvcCache      *workflowsvc.Service
	exec                  *Executor
	crypto                *SecretCrypto
	revs                  *coderevision.Store
	flagBundles           *features.FlagBundleService
	flagSvc               *features.Service
	onScheduleChange      func(workflowID, tenantID, companyID, cronExpr string, remove bool)
	// runFeed delivers live run updates and finished-run events.
	runFeed runFeed
	// cancels maps an in-flight async execution id -> its context.CancelFunc, so
	// CancelExecution can stop a running graph mid-execution (not just flip the DB row).
	cancels sync.Map
	// asyncSem is a counting semaphore that caps concurrent async workflow
	// executions at defaultAsyncConcurrency, preventing goroutine exhaustion
	// under burst traffic.
	asyncSem chan struct{}
	// asyncWg tracks in-flight async executions so Stop() can drain them before
	// the process exits.
	asyncWg sync.WaitGroup
	// processWorker advances async logic process runs on a bounded queue.
	processWorker *orchestration.ProcessRunWorker
	// runApprovals creates the approval requests parked runs wait for; nil
	// without a CRUD port.
	runApprovals workflowsvc.RunApprovals
	// pluginEnabled reports whether a plugin is on for a tenant; nil when the
	// host has no such switch. A tenant whose workflow plugin is off starts no
	// scheduled run.
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) (bool, error)
	// erpFunctions exposes the host's live function registry for dynamic
	// catalog discovery (lifecycle verbs registered by modules).
	erpFunctions func() *functions.Registry
	// erp reads records as the person who asks may see them; nil without a
	// CRUD port.
	erp    *erpAdapter
	people people
	// judge puts the company's own rules to the ERP's writes and actions, and
	// knows what such a rule can read; nil on a host without it.
	judge *rulehooks.Judge
	hooks *hookRules
	// audit records changes to what governs the module itself (the logic
	// approval gate). Never nil: without a host writer nothing is recorded.
	audit audit.Writer
}

// ServiceDeps are the collaborators NewService wires into the workflow service.
type ServiceDeps struct {
	Repo       *Repository
	CRUD       plugincaps.CRUDPort
	Flags      *features.Service
	Tax        plugincaps.TaxCalculationPort
	Loyalty    plugincaps.SalesLoyaltyPort
	Pricing    plugincaps.SalesPricingPort
	Promotions plugincaps.SalesPromotionsPort
	// AI is the platform's language model for the ai-* steps; nil when the
	// host offers none.
	AI     plugincaps.AITextPort
	Email  nodes.EmailService
	Crypto *SecretCrypto
	Outbox events.OutboxWriter
	// EventBus receives the run events when there is no outbox.
	EventBus *events.Bus
	TxMgr    db.TxManager
	// ERP are the host services ERP nodes need besides CRUD, TxMgr and Outbox.
	ERP ERPDeps
	// PlatformSecrets are server-level credentials, usable only by the tenants
	// listed in WORKFLOW_PLATFORM_SECRET_TENANTS.
	PlatformSecrets map[string]string
	// Audit is the host's audit trail; nil records nothing.
	Audit audit.Writer
}

// NewService wires the service, its executor and the async logic process worker.
func NewService(deps ServiceDeps) *Service {
	repo := deps.Repo
	svc := &Service{
		platformSecrets:       deps.PlatformSecrets,
		platformSecretTenants: platformSecretTenantsFromEnv(),
		repo:                  repo,
		crypto:                deps.Crypto,
		revs:                  RegisterCodeRevisionTargets(coderevision.NewStore(repo.pool, deps.TxMgr)),
		flagSvc:               deps.Flags,
		flagBundles:           features.NewFlagBundleServiceWithFlags(deps.Flags, repo.pool, deps.TxMgr),
		asyncSem:              make(chan struct{}, defaultAsyncConcurrency),
		runFeed:               runFeed{bus: deps.EventBus, outbox: deps.Outbox},
		pluginEnabled:         deps.ERP.PluginEnabled,
		erpFunctions:          deps.ERP.Functions,
		people:                people{crud: deps.CRUD},
		judge:                 deps.ERP.Rules,
		audit:                 deps.Audit,
	}
	if svc.audit == nil {
		svc.audit = audit.NullWriter{}
	}
	svc.templates = workflowservice.NewTemplateService(repo, func(logicKey string) string {
		if entry := LogicCatalogOrCustomEntry(logicKey); entry != nil {
			return entry.Representation
		}
		return ""
	}, svc.revs)
	// Platform credentials (the server env Slack token) are never part of the
	// shared base env: EnvForContext adds them only for the tenants listed in
	// WORKFLOW_PLATFORM_SECRET_TENANTS. Other tenants configure their own
	// under workflow secrets.
	env := nodes.Env{
		Email: deps.Email,
		JS:    scripting.NewJSExecutor(), Pricing: deps.Pricing, Promotions: deps.Promotions,
		Loyalty:        deps.Loyalty,
		Tax:            deps.Tax,
		AI:             deps.AI,
		DecisionTables: svc,
		Logic:          svc,
		Rules:          svc,
		EdgeFunctions:  svc,
	}
	if erp := newERPAdapter(deps); erp != nil {
		env.CRUD, env.Functions = erp, erp
		svc.erp = erp
	}
	svc.exec = NewExecutor(nodes.Default, env)
	svc.wireRunApprovals(deps.CRUD)
	// The logic sub-service is built before the process worker starts, so the
	// request path and the worker goroutine share one instance.
	svc.logic = logicsvc.NewService(logicRepoAdapter{repo: svc.repo}, newLogicHooks(svc))
	svc.logic.EnableCrossRequestCache(logicsvc.DefaultCrossRequestCacheTTL)
	if svc.repo != nil && svc.repo.pool != nil {
		svc.logic.EnableAsyncAudit(logicsvc.DefaultAsyncAuditConfig())
	}
	svc.hooks = newHookRules(svc)
	svc.judge.Use(svc.hooks)
	registerLogicRunner(svc)
	registerLogicProcessRunner(svc)
	svc.processWorker = NewProcessRunWorker(svc, defaultProcessWorkers, defaultProcessQueueSize)
	svc.startProcessRunWorker(logging.RootContext("workflow", "logic_process_worker"))
	return svc
}

// AttachScheduler hooks scheduled-trigger changes into the background scheduler
// and invalidates the ERP event-listener workflow cache on every save path that
// calls NotifyScheduleChange.
func (s *Service) AttachScheduler(rt *Runtime) {
	s.onScheduleChange = func(workflowID, tenantID, companyID, cronExpr string, remove bool) {
		if rt == nil {
			return
		}
		if rt.EventListener != nil {
			rt.EventListener.InvalidateCache(tenantID, companyID)
		}
		if rt.Scheduler == nil {
			return
		}
		if remove || cronExpr == "" {
			rt.Scheduler.RemoveJob(workflowID)
			return
		}
		rt.Scheduler.AddJob(workflowID, tenantID, companyID, cronExpr)
	}
}

// StopFlagCache stops the background pruner for the feature-flag cache used
// by this service, if one was wired at construction time.
func (s *Service) StopFlagCache() {
	s.flagSvc.Stop()
}
