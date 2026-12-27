package workflow

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	workflowhandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters"
	workflowcanvas "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/canvas"
	corehandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/core"
	workflowhttp "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/http"
	workflowlogic "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/logic"
	wfresources "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/resources"
	revisionshandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/revisions"
	workflowcatalog "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/catalog"
	workflowplatform "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/platform"
	nodereg "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/nodereg"
	workflowservice "github.com/LinearBits/linear-erp/internal/modules/workflow/service"
	"github.com/LinearBits/linear-erp/internal/platform/changenotify"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
)

// Handler is the HTTP adapter for workflow routes (embeds nested HTTP routes).
type Handler struct {
	*workflowhttp.Routes
	service *Service
	// pluginEnabled reports whether a plugin is enabled for a tenant
	// (pluginkit.ServiceDeps.PluginEnabled); public routes are gated on it.
	pluginEnabled       func(ctx context.Context, tenantID, pluginID string) (bool, error)
	tenantSecurity      pluginkit.ServiceDeps
	coreHTTPOnce        sync.Once
	coreHTTPCached      *corehandlers.HTTP
	canvasHTTPOnce      sync.Once
	canvasHTTPCached    *workflowcanvas.CanvasHTTP
	logicHTTPOnce       sync.Once
	logicHTTPCached     *workflowlogic.LogicHTTP
	revisionsHTTPOnce   sync.Once
	revisionsHTTPCached *revisionshandlers.HTTP
	resourceHTTPOnce    sync.Once
	resourceHTTPCached  *wfresources.HTTP
	templateHTTPOnce    sync.Once
	templateHTTPCached  *workflowhandlers.TemplateHTTP
}

// NewHandler creates a new workflow handler.
func NewHandler(svc *Service, jwt workflowhttp.JWTValidator, corsOrigins []string) *Handler {
	return &Handler{Routes: workflowhttp.NewRoutes(jwt, corsOrigins), service: svc}
}

// StartBackground implements [pluginkit.BackgroundStarter] for the workflow
// module. The platform rule content is written first: rules resolve platform
// rows, so a database migrated from nothing must have them before the first
// evaluation. A database that cannot take them is logged, not fatal: every
// rule then falls back to its caller's built-in policy until the next boot.
func (m *WorkflowModule) StartBackground(ctx context.Context) {
	m.wire()
	if err := m.svc.EnsurePlatformLogicTemplates(ctx); err != nil {
		logging.LogInfraFailure(ctx, "workflow.logic.platform_templates_ensure_failed", "workflow.WorkflowModule.StartBackground", "ensure_platform_logic_templates", err)
	}
	// Wire cross-replica LISTEN/NOTIFY invalidation so rule publishes,
	// workflow publishes, edge function changes, and module toggles invalidate
	// caches and push live updates to all replicas immediately.
	m.unsubChange = changenotify.Subscribe(func(ev changenotify.Event) {
		switch ev.Kind {
		case changenotify.KindLogic, changenotify.KindDecisionTable:
			rulecache.InvalidateLocal(ev.TenantID, ev.CompanyID)
		case changenotify.KindModule:
			// A company's rules on records and actions stop with the module.
			rulecache.InvalidateLocal(ev.TenantID, ev.CompanyID)
			fallthrough
		case changenotify.KindWorkflow:
			if m.runtime != nil && m.runtime.EventListener != nil {
				m.runtime.EventListener.InvalidateCache(ev.TenantID, ev.CompanyID)
			}
		}
	})
	// The switches before the rules are kept too, here and on the other replicas.
	m.unsubFlags = rulecache.RegisterInvalidator(func(tenantID, _ string) { features.InvalidateCompanyFlags(tenantID) })
	rulecache.SetForgetNotifier(func(notifyCtx context.Context, tenantID, companyID string) {
		changenotify.Publish(notifyCtx, m.deps.DB, changenotify.Event{
			Kind:      changenotify.KindLogic,
			TenantID:  tenantID,
			CompanyID: companyID,
		})
	})
	changenotify.StartListener(ctx, m.deps.DB)
	m.runtime.Start(ctx)
}

// Shutdown implements [pluginkit.Shutdowner] and stops the workflow cron scheduler
// and drains the async logic process worker.
func (m *WorkflowModule) Shutdown(ctx context.Context) error {
	if m.unsubChange != nil {
		m.unsubChange()
		m.unsubChange = nil
	}
	if m.unsubFlags != nil {
		m.unsubFlags()
		m.unsubFlags = nil
	}
	rulecache.SetForgetNotifier(nil)
	if m.runtime != nil {
		m.runtime.Stop()
	}
	if m.svc != nil {
		return m.svc.Shutdown(ctx)
	}
	return nil
}

// WorkflowModule implements pluginkit.Module for the workflow designer.
type WorkflowModule struct {
	pluginkit.NoOpMethods
	deps        pluginkit.ServiceDeps
	wireOnce    sync.Once
	handler     *Handler
	runtime     *Runtime
	svc         *Service
	unsubChange func()
	unsubFlags  func()
	// functions is the host's function registry; ERP nodes run ERP functions
	// (lifecycle actions, reports) through it.
	functions atomic.Pointer[functions.Registry]
}

// RegisterFunctions registers the Settings > Workflow functions and keeps the
// registry every module registers into, for the ERP nodes.
func (m *WorkflowModule) RegisterFunctions(registry any) {
	if reg, ok := functions.AsRegistry(registry); ok {
		m.functions.Store(reg)
		registerSettingsFunctions(reg, features.NewService(repository.NewPostgresEntityRepository(m.deps.DB)))
	}
}

// NewModule creates a new workflow module.
func NewModule(deps pluginkit.ServiceDeps) *WorkflowModule {
	authz := pluginkit.AuthorizationFromRegistry(deps.Registry)
	SetAuthorizationPort(authz)
	workflowservice.SetAuthorizationPort(authz)
	workflowplatform.SetAuthorizationPort(authz)
	mod := &WorkflowModule{deps: deps}
	return mod
}

func (m *WorkflowModule) wire() {
	m.wireOnce.Do(func() {
		repo := NewRepository(m.deps.DB)
		secrets := buildSecrets(m.deps.Config)
		email := buildEmailService(m.deps.EmailSvc)
		crypto := NewSecretCrypto(m.deps.Config.EncryptionKey, m.deps.Config.EncryptionKeysPrevious...)
		// The AI capability's proxy also takes full text requests.
		aiText, _ := pluginkit.AIFromRegistry(m.deps.Registry).(plugincaps.AITextPort)
		m.svc = NewService(ServiceDeps{
			Repo:       repo,
			CRUD:       m.deps.CRUD,
			Flags:      features.NewService(repository.NewPostgresEntityRepository(m.deps.DB)),
			Tax:        pluginkit.TaxCalculationFromRegistry(m.deps.Registry),
			Loyalty:    pluginkit.SalesLoyaltyFromRegistry(m.deps.Registry),
			Pricing:    pluginkit.SalesPricingFromRegistry(m.deps.Registry),
			Promotions: pluginkit.SalesPromotionsFromRegistry(m.deps.Registry),
			AI:         aiText,
			Email:      email,
			Crypto:     crypto,
			Outbox:     m.deps.Outbox,
			EventBus:   m.deps.EventBus,
			TxMgr:      m.deps.TxMgr,
			ERP: ERPDeps{
				Services:      entityaccess.NewResolver(crud.DefaultRegistry(), m.deps.CRUD, m.deps.EventBus, m.deps.Redis, m.deps.Outbox, m.deps.TxMgr),
				PluginEnabled: m.deps.PluginEnabled,
				Functions:     m.functions.Load,
				Rules:         m.deps.Rules,
			},
			PlatformSecrets: secrets,
			Audit:           m.deps.Audit,
		})
		workflowcatalog.UsePlaces(m.svc.hookPlace)
		rt := NewRuntime(m.svc, m.deps.EventBus)
		// Gate the ERP bus listener with the same PluginEnabled check used
		// by the HTTP handlers, so disabling the workflow plugin for a tenant
		// also stops auto-triggered workflow executions for that tenant.
		rt.EventListener.WithPluginEnabled(m.deps.PluginEnabled)
		m.svc.AttachScheduler(rt)
		m.runtime = rt
		m.handler = NewHandler(m.svc, m.deps.JWT, m.deps.Config.CORSOrigins)
		m.handler.pluginEnabled = m.deps.PluginEnabled
		m.handler.tenantSecurity = m.deps
	})
}

func (m *WorkflowModule) handlerOrBuild() *Handler {
	m.wire()
	return m.handler
}

func init() {
	nodereg.RegisterAll()
	// Internal workflow-engine tables — registered for repository lookup only;
	// not exposed as CRUD entities in the workflow plugin manifest.
	// Names are deduped against manifest EntityWithPolicy entries; workflowlogic
	// intentionally aliases the workflows table under a separate RBAC key.
	entityregistry.Register(entityregistry.EntityDefinition{Name: "workflowsecret", TableName: "workflow_secrets", Internal: true})
	entityregistry.Register(entityregistry.EntityDefinition{Name: "workflowscheduledtrigger", TableName: "workflow_scheduled_triggers", Internal: true})
	entityregistry.Register(entityregistry.EntityDefinition{Name: "logicexecution", TableName: "logic_executions", Internal: true})
	entityregistry.Register(entityregistry.EntityDefinition{Name: "workflowlogic", TableName: "workflows", Internal: true})

	pluginkit.RegisterModule(workflowManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

func (m *WorkflowModule) Name() string { return "workflow" }

func (m *WorkflowModule) RegisterRoutes(r any) {
	router := pluginkit.MustChiRouter(r, "workflow")
	h := m.handlerOrBuild()
	router.Route("/workflow", func(sub chi.Router) {
		h.Mount(sub)
	})
}

func (m *WorkflowModule) RegisterPublicRoutes(r any) {
	router := pluginkit.MustChiRouter(r, "workflow")
	router.Route("/workflow", func(r chi.Router) {
		h := m.handlerOrBuild()
		h.MountPublic(r)
	})
}

// RegisterRetentionHooks contributes per-company workflow run history purging
// to the platform retention job.
func (m *WorkflowModule) RegisterRetentionHooks(deps pluginkit.RetentionDeps, register func(pluginkit.RetentionHook)) {
	register(pluginkit.RetentionHook{
		Name: "workflow_runs",
		Run: func(ctx context.Context, pool db.Pool) error {
			return PurgeRunHistory(ctx, deps.EffectivePool(pool), time.Now())
		},
	})
}

func (m *WorkflowModule) RegisterCapabilities(registry pluginkit.ServiceRegistry, extensions pluginkit.ModuleServices) {
	m.wire()
	pluginkit.RegisterCapabilityBindings(registry,
		pluginkit.BindCapability(plugincaps.CapWorkflow, NewWorkflowExecutePort(m.svc)),
		pluginkit.BindCapability(plugincaps.CapWorkflowOwner, NewWorkflowOwnerPort(m.deps.DB)),
	)
}
