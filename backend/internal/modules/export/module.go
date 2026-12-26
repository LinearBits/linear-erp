package export

import (
	"context"
	"time"

	"github.com/go-chi/chi/v5"

	exporthttp "github.com/LinearBits/linear-erp/internal/modules/export/handlers/http"
	"github.com/LinearBits/linear-erp/internal/modules/export/service"
	"github.com/LinearBits/linear-erp/internal/modules/export/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Module implements the pluginkit.Module interface for data export.
type Module struct {
	svc     types.ExportService
	authz   plugincaps.AuthorizationPort
	imports *service.ImportService
	deps    pluginkit.ServiceDeps
	pluginkit.NoOpMethods
}

// NewModule creates the export module.
func NewModule(svc types.ExportService, authz plugincaps.AuthorizationPort) *Module {
	return &Module{
		svc:   svc,
		authz: authz,
	}
}

func init() {
	pluginkit.RegisterModule(exportManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		_ = pluginkit.MustModuleServices(container, "export")
		svc := service.NewService(deps, deps.Config.ExportMaxRows)
		if deps.EntityCRUD != nil {
			deps.EntityCRUD.Register("ImportHistory", service.NewImportHistoryService(deps))
		}
		module := NewModule(svc, pluginkit.AuthorizationFromRegistry(deps.Registry))
		module.imports, module.deps = service.NewImportService(deps, deps.DB), deps
		return module
	})
}

func (m *Module) Name() string { return "export" }

// RegisterFunctions registers the steps of an import from a file.
func (m *Module) RegisterFunctions(registry any) {
	if m.imports != nil {
		service.RegisterImportFunctions(functions.MustRegistry(registry, "export"), m.imports)
	}
}

// RegisterJobs runs the imports people start, and takes back those they undo.
func (m *Module) RegisterJobs(jdeps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	pool := jdeps.EffectivePool(m.deps.DB)
	background := service.NewImportService(m.deps, pool)
	register(pluginkit.BackgroundJobSpec{
		Name: "file-imports",
		Run: func(ctx context.Context) {
			jobs.RunPeriodicLocked(ctx, pool, "file-imports", jobs.AdvisoryLockKeyFileImports, 3*time.Second,
				"job.file_imports.loop_started", "job.file_imports.loop_stopped", background.RunDue)
		},
	})
}

func (m *Module) RegisterRoutes(router any) {
	r := pluginkit.MustChiRouter(router, "export")
	r.Route("/export", func(r chi.Router) {
		exporthttp.NewRoutes(m.svc, m.authz).WithPluginEnabled(m.deps.IsPluginEnabled).Mount(r)
	})
}
