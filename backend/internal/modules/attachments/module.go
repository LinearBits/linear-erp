// Package attachments keeps private files with business records.
package attachments

import (
	"context"
	"time"

	attachmentshttp "github.com/LinearBits/linear-erp/internal/modules/attachments/handlers/http"
	"github.com/LinearBits/linear-erp/internal/modules/attachments/repository"
	"github.com/LinearBits/linear-erp/internal/modules/attachments/service"
	"github.com/LinearBits/linear-erp/internal/modules/attachments/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/http/ratelimit"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
)

const purgeAt = 3*time.Hour + 40*time.Minute

// Module is the attachments module.
type Module struct {
	pluginkit.NoOpMethods
	deps pluginkit.ServiceDeps
	svc  *service.Service
}

func init() {
	pluginkit.RegisterModule(attachmentsManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return NewModule(deps)
	})
}

// NewModule builds the module over deps.
func NewModule(deps pluginkit.ServiceDeps) *Module {
	// The server refuses to start with storage it cannot open; a build without
	// it (the API export) never serves a file.
	files, err := storage.ForConfig(deps.Config)
	if err != nil {
		files = nil
	}
	authz := pluginkit.AuthorizationFromRegistry(deps.Registry)
	records := entityaccess.New(deps.CRUD, deps.TxMgr, authz,
		entityaccess.NewResolver(crud.DefaultRegistry(), deps.CRUD, deps.EventBus, deps.Redis, deps.Outbox, deps.TxMgr))
	return &Module{deps: deps, svc: service.New(deps.DB, deps.TxMgr, repository.New(deps.DB), files, records, authz, deps.Audit, maxBytes(deps.Config.AttachmentMaxMB))}
}

func maxBytes(mb int64) int64 {
	if mb <= 0 {
		mb = 20
	}
	return mb << 20
}

func (m *Module) Name() string { return types.ModuleID }

// RegisterFunctions registers the list and removal of a record's files.
func (m *Module) RegisterFunctions(registry any) {
	service.RegisterFunctions(functions.MustRegistry(registry, types.ModuleID), m.svc)
}

// RegisterRoutes mounts the upload and the download. An upload path ends in
// /files: only those take a multipart body.
func (m *Module) RegisterRoutes(r any) {
	router := pluginkit.MustChiRouter(r, types.ModuleID)
	h := attachmentshttp.NewRoutes(m.svc)
	router.With(ratelimit.IntegrationUserRateLimitMiddleware(m.deps.Redis, 120, 10*time.Minute, "upload")).
		Post("/attachments/{entityType}/{entityId}/files", h.HandleUpload)
	router.Get("/attachments/{id}/file", h.HandleDownload)
}

// RegisterCapabilities offers the files to the modules that own the records.
func (m *Module) RegisterCapabilities(registry pluginkit.ServiceRegistry, _ pluginkit.ModuleServices) {
	pluginkit.RegisterCapabilityBindings(registry, pluginkit.BindCapability(plugincaps.CapAttachments, m.svc))
}

// RegisterJobs deletes the bytes of files removed a while ago, once a day.
func (m *Module) RegisterJobs(jdeps pluginkit.BackgroundJobDeps, register func(pluginkit.BackgroundJobSpec)) {
	pool := jdeps.EffectivePool(m.deps.DB)
	register(pluginkit.BackgroundJobSpec{
		Name: "attachments-purge",
		Run: func(ctx context.Context) {
			jobs.RunDailyAt(ctx, pool, "attachments-purge", jobs.AdvisoryLockKeyAttachmentPurge, purgeAt, func(ctx context.Context) error {
				return m.Purge(ctx, time.Now())
			})
		},
	})
}

// Purge deletes the bytes of the files removed longer ago than they are kept.
func (m *Module) Purge(ctx context.Context, now time.Time) error { return m.svc.Purge(ctx, now) }
