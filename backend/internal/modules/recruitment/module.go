package recruitment

import (
	"context"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/recruitment/interviewcanvas"
	recruitmentservice "github.com/LinearBits/linear-erp/internal/modules/recruitment/service"
	recruitmenttypes "github.com/LinearBits/linear-erp/internal/modules/recruitment/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

type Module struct {
	pluginkit.Plugin
	interviews *interviewcanvas.Handler
}

// StartBackground subscribes this replica to interview room events.
func (m *Module) StartBackground(ctx context.Context) { m.interviews.StartRealtime(ctx) }

func NewModule(deps pluginkit.ServiceDeps) *Module {
	spec := recruitmenttypes.PluginSpec()
	svc := recruitmentservice.New(deps)
	icHandler := interviewcanvas.NewHandler(
		interviewcanvas.NewRepository(deps.DB),
		deps.JWT,
		deps.Redis,
		deps.Config.CORSOrigins,
		deps.IsPluginEnabled,
		pluginkit.AuthorizationFromRegistry(deps.Registry),
	)
	if deps.CompanyAccess != nil {
		icHandler.WithSecurityDeps(deps.TenantSecurity, deps.CompanyAccess.CheckUserCompanyAccess)
	} else if deps.TenantSecurity != nil {
		icHandler.WithSecurityDeps(deps.TenantSecurity, nil)
	}
	return &Module{interviews: icHandler, Plugin: entityplugin.NewPromotedModule(deps, spec, pluginManifest, entityplugin.PromotedOptions{
		Configurers: map[string]entityplugin.EntityConfigMutator{
			recruitmenttypes.EntityJobPosting:     svc.JobPostingConfig(),
			recruitmenttypes.EntityJobApplication: svc.JobApplicationConfig(),
		},
		Functions: entityplugin.WithFunctionRegistry(func(registry *functions.Registry) {
			recruitmentservice.RegisterFunctions(registry, svc)
		}),
		Routes: icHandler.MountAuthed,
		PublicRoutes: pluginkit.WithChiRouter(func(r chi.Router) {
			r.Group(func(r chi.Router) {
				r.Use(ratelimit.RateLimitMiddleware(5))
				icHandler.MountPublic(r)
			})
		}),
	})}
}

var (
	_ pluginkit.Plugin            = (*Module)(nil)
	_ pluginkit.BackgroundStarter = (*Module)(nil)
)
