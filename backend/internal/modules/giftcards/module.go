package giftcards

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"

	giftcardshttp "github.com/LinearBits/linear-erp/internal/modules/giftcards/handlers/http"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/repository"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/service"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		repo := repository.NewRepository(deps.DB)
		svc := service.NewService(deps, repo)
		RegisterCRUDServices(deps.EntityCRUD, svc)
		m := NewModule(svc, pluginkit.AuthorizationFromRegistry(deps.Registry))
		m.deps = deps
		return m
	})
}

type Module struct {
	authz plugincaps.AuthorizationPort
	pluginkit.NoOpMethods
	svc  types.Service
	deps pluginkit.ServiceDeps
}

func NewModule(svc types.Service, authz plugincaps.AuthorizationPort) *Module {
	return &Module{
		svc:   svc,
		authz: authz,
	}
}

func (m *Module) Name() string { return "giftcards" }

// RegisterJobs registers the breakage run: hourly on one replica, it
// recognises the expired balances of companies that turned automatic
// breakage on, so each is taken within an hour of its expiry day ending.
func (m *Module) RegisterJobs(jdeps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	runner, ok := m.svc.(types.BreakageRunner)
	if !ok {
		return
	}
	pool := jdeps.EffectivePool(m.deps.DB)
	var enabled func(ctx context.Context, tenantID, pluginID string) bool
	if m.deps.PluginEnabled != nil {
		enabled = m.deps.IsPluginEnabled
	}
	breakage := service.NewBreakageJob(pool, runner, enabled)
	register(pluginkit.BackgroundJobSpec{
		Name: "giftcard-breakage",
		Run: func(ctx context.Context) {
			jobs.RunPeriodicLocked(ctx, pool, "giftcard-breakage", jobs.AdvisoryLockKeyGiftCardBreakage, time.Hour,
				"job.giftcard_breakage.loop_started", "job.giftcard_breakage.loop_stopped",
				func(lockCtx context.Context) {
					if _, err := breakage.RunOnce(lockCtx); err != nil {
						logging.InfraEvent(lockCtx, slog.LevelWarn, "job.giftcard_breakage.failed", logging.ErrorAttr(err))
					}
				})
		},
	})
}

func (m *Module) RegisterRoutes(r any) {
	router := pluginkit.MustChiRouter(r, "giftcards")
	router.Route("/giftcards", func(r chi.Router) {
		giftcardshttp.NewRoutes(m.svc, m.authz).Mount(r)
	})
}
