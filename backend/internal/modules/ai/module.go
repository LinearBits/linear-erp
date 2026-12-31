package ai

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"

	aihttp "github.com/LinearBits/linear-erp/internal/modules/ai/handlers/http"
	aiservice "github.com/LinearBits/linear-erp/internal/modules/ai/service"
	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// aiHTTPRateLimitPerMinute caps LLM HTTP calls per tenant — these endpoints proxy
// to paid third-party APIs and must not be abused for cost amplification.
const aiHTTPRateLimitPerMinute = 30

// AIModule provides the AI capability (text and image generation
// metered by the per-tenant monthly budget) and the assistant chat route.
type AIModule struct {
	pluginkit.NoOpMethods
	deps pluginkit.ServiceDeps
	svc  types.Service
	// functions is the host's function registry: the assistant looks things
	// up through the read-only functions the other modules register.
	functions *atomic.Pointer[functions.Registry]
}

// NewModule creates a new AI Module instance.
func NewModule(deps pluginkit.ServiceDeps, svc types.Service) *AIModule {
	return &AIModule{deps: deps, svc: svc}
}

func init() {
	pluginkit.RegisterModule(aiManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		registry := &atomic.Pointer[functions.Registry]{}
		options := []aiservice.Option{aiservice.WithERPAccess(aiservice.ERPAccess{
			Functions:     registry.Load,
			PluginEnabled: deps.PluginEnabled,
			Authz:         pluginkit.AuthorizationFromRegistry(deps.Registry),
		})}
		// The uploads the files route stores are where bills are read from.
		// The server fails to start elsewhere when its storage is
		// misconfigured; here that only leaves bills unread.
		if files, err := storage.ForConfig(deps.Config); err == nil {
			options = append(options, aiservice.WithFiles(files))
		}
		if deps.DB != nil {
			options = append(options, aiservice.WithPredictions(
				aiservice.NewPredictionReader(deps.DB).WithAuthz(pluginkit.AuthorizationFromRegistry(deps.Registry)),
			))
		}
		// "Today" in a prompt is the company's day, as in the ERP's reports.
		options = append(options, aiservice.WithCompanyZone(func(ctx context.Context) *time.Location {
			companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
			if companyID == "" || deps.CRUD == nil {
				return time.UTC
			}
			company, err := deps.CRUD.Get(ctx, "Company", companyID)
			if err != nil || company == nil {
				return time.UTC
			}
			return validitywindow.Location(crud.Stringify(company["timezone"]))
		}))
		module := NewModule(deps, aiservice.NewService(deps.Config, aiservice.NewQuotaStore(deps.DB), options...))
		module.functions = registry
		return module
	})
}

// RegisterFunctions keeps the registry every module registers into; the AI
// module registers no function of its own.
func (m *AIModule) RegisterFunctions(registry any) {
	if reg, ok := functions.AsRegistry(registry); ok && m.functions != nil {
		m.functions.Store(reg)
	}
}

func (m *AIModule) Name() string { return "ai" }

func (m *AIModule) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapability(registry, pluginkit.AICapability, m.svc)
}

func (m *AIModule) RegisterRoutes(r any) {
	router := pluginkit.MustChiRouter(r, "ai")
	router.Route("/ai", func(r chi.Router) {
		r.Use(m.rateLimit())
		r.Use(platformhttp.AIRouteTimeout)
		assistant, _ := m.svc.(types.Assistant)
		routes := aihttp.NewRoutes(m.svc, assistant, pluginkit.AuthorizationFromRegistry(m.deps.Registry))
		if reports, ok := m.svc.(types.ReportPlanner); ok {
			routes.WithReports(reports)
		}
		if bills, ok := m.svc.(types.BillReader); ok {
			routes.WithBills(bills)
		}
		if m.deps.DB != nil {
			routes.WithPredictions(
				aiservice.NewPredictionReader(m.deps.DB).WithAuthz(pluginkit.AuthorizationFromRegistry(m.deps.Registry)),
			)
		}
		routes.Mount(r)
	})
}

// rateLimit is the AI routes' own budget per tenant. It is not
// ratelimit.TenantRateLimitMiddleware: with Redis that one counts on the key
// of the API-wide tenant limiter, which every authenticated request has
// already passed, so the AI limit was compared with all of the tenant's
// traffic. Without Redis the budget is per instance.
//
// Only the requests that reach a model count: GET /ai/assistant, which every
// assistant and report page asks on opening, calls none, and counting it let
// a team opening those pages use up the budget their questions need.
func (m *AIModule) rateLimit() func(http.Handler) http.Handler {
	var limit func(http.Handler) http.Handler
	if m.deps.Redis == nil {
		limit = ratelimit.NewTenantRateLimiter(aiHTTPRateLimitPerMinute).Middleware
	} else {
		limit = ratelimit.PluginRateLimitMiddleware(m.deps.Redis, aiHTTPRateLimitPerMinute, time.Minute,
			func(*http.Request) string { return m.Name() })
	}
	return func(next http.Handler) http.Handler {
		limited := limit(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				next.ServeHTTP(w, r)
				return
			}
			limited.ServeHTTP(w, r)
		})
	}
}

var _ pluginkit.CapabilityRegistrar = (*AIModule)(nil)
