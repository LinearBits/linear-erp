package pluginkit

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/companymail"
	"github.com/LinearBits/linear-erp/internal/platform/companytext"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
	"github.com/LinearBits/linear-erp/internal/platform/textqueue"
)

// JWTManager defines the interface for JWT token management to avoid
// circular dependencies between appdeps and platform/auth.
type JWTManager interface {
	GenerateTokenWithTTL(userID, tenantID, email, role string, ttl time.Duration) (string, error)
	GenerateTokenFromClaims(c *claims.Claims) (string, error)
	GenerateTokenFromClaimsWithTTL(c *claims.Claims, ttl time.Duration) (string, error)
	ValidateToken(ctx context.Context, tokenString string) (*claims.Claims, error)
	// RevokeUserTokens invalidates every access token issued to the user so far.
	RevokeUserTokens(ctx context.Context, userID string) error
}

// CompanyAccessChecker verifies whether a user may act within a company boundary.
// This interface is defined here so ServiceDeps can hold it without importing a
// module package (which would create an import cycle). The concrete implementation
// is *dbgen.Queries; modules may declare local aliases of this same contract.
type CompanyAccessChecker interface {
	CheckUserCompanyAccess(ctx context.Context, userID, companyID, tenantID string) (bool, error)
}

// ServiceDeps is the infrastructure every module is built from. The composition
// root sets every field before any module is constructed, so modules never
// nil-check them. Business services of other modules are not fields here: they
// are capabilities resolved per call through Registry.
type ServiceDeps struct {
	Config   config.Config
	Embedded bool

	// Clock is the time source. Modules read the current time via d.Now(ctx)
	// so time-dependent rules are deterministic under test.
	Clock Clock

	// EgressPort is the outbound-HTTP seam: vendor adapters send requests
	// through it (SSRF-hardened in production, mockable in tests).
	EgressPort EgressPort

	TxMgr    db.TxManager
	EventBus *events.Bus
	Redis    *redis.Client
	DB       db.Pool // Postgres primary pool — writes and transactions
	ReadPool db.Pool // read replica pool; the primary pool when no replica is configured
	Audit    audit.Writer
	JWT      JWTManager
	// HandoffStore is the single shared single-use handoff code store used by
	// both ERP's auth HTTP handlers and the Linear Pad identity bridge.
	HandoffStore any
	Outbox       events.OutboxWriter
	// EmailSvc sends transactional emails (password reset, invitations, etc.).
	// Typed concretely as *email.Service to eliminate runtime type assertions.
	EmailSvc *email.Service
	// Mail queues email to people outside the workspace in the transaction of
	// the change it is about; a worker sends it.
	Mail *mailqueue.Queue
	// CompanyMail keeps the mail server a company sends through instead of the
	// installation's shared address.
	CompanyMail *companymail.Service
	// OnlinePay keeps the account a company takes online payments through and
	// the payments its customers start.
	OnlinePay *onlinepay.Service
	// Texts queues text messages to people outside the workspace, like Mail.
	Texts *textqueue.Queue
	// CompanyText keeps the Twilio account a company texts its customers from.
	CompanyText *companytext.Service
	// Registry resolves cross-module capabilities per call. Each module gets
	// the registry bound to its own plugin ID (ForPlugin), so its resolves are
	// checked against its manifest's Requires/Uses.
	Registry ServiceRegistry
	// CRUD is the platform's generic entity data port.
	CRUD plugincaps.CRUDPort
	// EntityCRUD binds entity-name → CRUD service implementations for the
	// generic entity HTTP handlers.
	EntityCRUD EntityCRUDBinder
	// CompanyAccess checks user↔company membership (backed by *dbgen.Queries).
	CompanyAccess CompanyAccessChecker
	// TenantSecurity is the one tenant IP-allowlist store: the request pipeline
	// enforces it and the system module edits it, sharing its cache.
	TenantSecurity *erpsecurity.Store
	// Extensions runs the hooks other modules declared on a record's writes.
	Extensions *extensions.Registry
	// Rules puts the company's own rules to every record change and action. A
	// module does not ask it: the entity services, Outbox and the function
	// registry do.
	Rules *rulehooks.Judge
	// PluginEnabled reports whether a plugin is enabled for a tenant. Modules
	// gate their event-bus subscribers and periodic jobs behind it so a
	// disabled plugin produces no side effects. An error means enablement is
	// unknown: an event subscriber returns it so the outbox retries instead of
	// recording the event as handled.
	PluginEnabled func(ctx context.Context, tenantID, pluginID string) (bool, error)
}

// IsPluginEnabled reports whether pluginID is enabled for tenantID, treating
// an unknown enablement (lookup error) as disabled; periodic jobs use it and
// simply retry on their next run.
func (d ServiceDeps) IsPluginEnabled(ctx context.Context, tenantID, pluginID string) bool {
	ok, err := d.PluginEnabled(ctx, tenantID, pluginID)
	return ok && err == nil
}

// EntityCRUDBinder is the composition-root seam for entity CRUD service
// registration. Implemented by platform/crud without pluginkit importing crud
// (avoids a cycle: crud already imports pluginkit).
type EntityCRUDBinder interface {
	Register(entityName string, service any)
}

// ReadCtx marks ctx for read-replica routing when pools are wrapped in ReadWritePool.
func ReadCtx(ctx context.Context) context.Context {
	return db.WithReadOnly(ctx)
}

// Module is the self-registration interface every feature module implements.
type Module interface {
	Name() string
	RegisterFunctions(registry any) // Use any to avoid circular dependency with platform/functions
	RegisterRoutes(router any)      // Use any to avoid circular dependency with chi
	RegisterPublicRoutes(router any)
	RegisterSubscribers(bus *events.Bus)
}

// RecordExtender is an OPTIONAL interface a Module implements when its manifest
// declares Extends. The composition root registers the hooks at startup and
// refuses to start when they and the manifest differ.
type RecordExtender interface {
	RecordHooks() []extensions.Hook
}

// CapabilityRegistrar is implemented by modules that publish plugincaps ports at
// startup. The composition root calls RegisterCapabilities after all modules are
// constructed so ports are registered in dependency order. registry is typed
// directly as ServiceRegistry (not any) since both live in pluginkit now —
// there is no cross-package cycle to dodge.
type CapabilityRegistrar interface {
	RegisterCapabilities(registry ServiceRegistry, extensions ModuleServices)
}

// Shutdowner is an OPTIONAL interface a Module may implement to release
// resources during graceful shutdown (close pools, flush queues, stop workers).
// It is additive: the core Module interface is unchanged, so modules that have
// no teardown work simply do not implement it. The platform enumerates
// registered modules during shutdown and, for each one that implements
// Shutdowner, calls Shutdown in reverse registration order before the database
// pool closes, honoring the shutdown context's deadline.
type Shutdowner interface {
	Shutdown(ctx context.Context) error
}

// BackgroundStarter is an OPTIONAL interface a Module may implement to start
// long-running background workers (cron schedulers, listeners) after bootstrap.
// The platform calls StartBackground on each implementor in registration order
// after modules are wired.
type BackgroundStarter interface {
	StartBackground(ctx context.Context)
}

// BackgroundJobDeps supplies runtime infrastructure pools needed by supervised
// jobs registered via JobRegistrar without exposing platform/jobs cycles.
type BackgroundJobDeps struct {
	Pool db.Pool
}

// EffectivePool returns d.Pool if set, falling back to the module's default DB pool.
func (d BackgroundJobDeps) EffectivePool(fallback db.Pool) db.Pool {
	if d.Pool != nil {
		return d.Pool
	}
	return fallback
}

// BackgroundJobSpec describes a supervised background job contributed by a
// module to the platform's job runner. Using this seam via JobRegistrar keeps
// internal/platform/app free of direct feature-module imports.
type BackgroundJobSpec struct {
	Name     string
	Critical bool
	Run      func(ctx context.Context)
}

// JobRegistrar is an OPTIONAL interface a Module may implement to register
// supervised periodic, daily, or critical workers onto the platform job runner.
type JobRegistrar interface {
	RegisterJobs(deps BackgroundJobDeps, register func(BackgroundJobSpec))
}

// RetentionDeps supplies runtime pool and retention windows to module-owned
// retention hooks registered via RetentionRegistrar.
type RetentionDeps struct {
	Pool              db.Pool
	FileRetentionDays int
}

// EffectivePool returns d.Pool if set, falling back to the module's default DB pool.
func (d RetentionDeps) EffectivePool(fallback db.Pool) db.Pool {
	if d.Pool != nil {
		return d.Pool
	}
	return fallback
}

// RetentionHook describes a module-owned retention subjob executed under the
// platform's global retention advisory lock and tenant bypass context.
type RetentionHook struct {
	Name string
	Run  func(ctx context.Context, pool db.Pool) error
}

// RetentionRegistrar is an OPTIONAL interface a Module may implement to register
// retention cleanup subjobs without internal/platform/app importing feature modules.
type RetentionRegistrar interface {
	RegisterRetentionHooks(deps RetentionDeps, register func(RetentionHook))
}

// NullCompanyCleanupHook runs a module-owned cleanup or warning pass under
// tenant.BypassContext for rows where company_id is NULL. It returns true when
// any query failed.
type NullCompanyCleanupHook func(ctx context.Context, pool db.Pool) bool

// NullCompanyCleanupRegistrar is an OPTIONAL interface a Module may implement to
// contribute NULL-company session cleanup checks without platform imports.
type NullCompanyCleanupRegistrar interface {
	RegisterNullCompanyCleanups(register func(NullCompanyCleanupHook))
}

// ModuleServices holds wired domain services produced during bootstrap.
// Prefer typed plugincaps ports via ServiceDeps.Registry for cross-module deps.
// Builtin domain services bind via pluginkit.BindModuleService + ModuleService*
// constants (writes typed fields). RegisterExtension remains for Cap* overflow only.
// This is a placeholder in pluginkit to avoid circular dependencies.
// The actual implementation remains in platform/app.
type ModuleServices interface {
	RegisterExtension(name string, svc any)
	GetExtension(name string) (any, bool)
	GetServiceRegistry() any
}

// ModuleProvider is a factory function that modules implement to register themselves.
type ModuleProvider func(deps ServiceDeps, container any) Module

// NamedModuleProvider pairs a module factory with its plugin manifest ID.
// Empty ID means "legacy anonymous provider" — selective boot always constructs it.
type NamedModuleProvider struct {
	ID       string
	Provider ModuleProvider
}

// ProviderRegistry stores compile-time module providers behind an injectable,
// instance-backed surface while preserving package-level registration helpers.
type ProviderRegistry struct {
	mu        sync.RWMutex
	providers []NamedModuleProvider
}

// NewProviderRegistry creates an empty module-provider registry.
func NewProviderRegistry() *ProviderRegistry {
	return &ProviderRegistry{}
}

var defaultProviderRegistry = NewProviderRegistry()

// DefaultProviderRegistry returns the process-wide registry used by init-time
// module self-registration.
func DefaultProviderRegistry() *ProviderRegistry {
	return defaultProviderRegistry
}

// RegisterNamedProvider adds a module provider keyed by plugin manifest ID.
func RegisterNamedProvider(id string, p ModuleProvider) {
	DefaultProviderRegistry().RegisterNamed(id, p)
}

// RegisterNamed adds a module provider keyed by plugin ID.
func (r *ProviderRegistry) RegisterNamed(id string, p ModuleProvider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers = append(r.providers, NamedModuleProvider{ID: id, Provider: p})
}

// GetRegisteredProviders returns a copy of the current module provider funcs.
func GetRegisteredProviders() []ModuleProvider {
	named := DefaultProviderRegistry().AllNamed()
	out := make([]ModuleProvider, len(named))
	for i, n := range named {
		out[i] = n.Provider
	}
	return out
}

// GetNamedRegisteredProviders returns providers with their plugin IDs.
func GetNamedRegisteredProviders() []NamedModuleProvider {
	return DefaultProviderRegistry().AllNamed()
}

// All returns a copy of the registry's current module provider funcs.
func (r *ProviderRegistry) All() []ModuleProvider {
	named := r.AllNamed()
	out := make([]ModuleProvider, len(named))
	for i, n := range named {
		out[i] = n.Provider
	}
	return out
}

// AllNamed returns a copy of the registry's named providers.
func (r *ProviderRegistry) AllNamed() []NamedModuleProvider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p := make([]NamedModuleProvider, len(r.providers))
	copy(p, r.providers)
	return p
}

// ResetProvidersForTest resets the registered module providers to a specific slice.
// This is strictly for unit testing. Providers are stored with empty IDs.
func ResetProvidersForTest(newProviders []ModuleProvider) {
	named := make([]NamedModuleProvider, len(newProviders))
	for i, p := range newProviders {
		named[i] = NamedModuleProvider{Provider: p}
	}
	DefaultProviderRegistry().ResetNamed(named)
}

// ResetNamed replaces the registry's named provider slice.
func (r *ProviderRegistry) ResetNamed(newProviders []NamedModuleProvider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers = append([]NamedModuleProvider(nil), newProviders...)
}
