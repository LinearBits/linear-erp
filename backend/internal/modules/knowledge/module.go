// Package knowledge is the knowledge base: documents, document versions and
// knowledge-base bookmarks, served through the generic entity API.
package knowledge

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/knowledge/service"
	"github.com/LinearBits/linear-erp/internal/modules/knowledge/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type Module struct {
	pluginkit.NoOpMethods
}

func init() {
	pluginkit.RegisterModule(knowledgeManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		_ = pluginkit.MustModuleServices(container, types.ModuleID)
		RegisterCRUDServices(deps)
		return &Module{}
	})
}

// RegisterCRUDServices binds the knowledge entities' guarded CRUD services.
func RegisterCRUDServices(deps pluginkit.ServiceDeps) {
	if deps.EntityCRUD == nil {
		return
	}
	deps.EntityCRUD.Register(types.EntityDocument, service.NewDocumentReadService(deps))
	deps.EntityCRUD.Register(types.EntityDocumentVersion, service.NewDocumentVersionReadService(deps))
	deps.EntityCRUD.Register(types.EntityKbBookmark, service.NewKbBookmarkService(deps))
}

func (m *Module) Name() string { return types.ModuleID }

// RegisterRoutes adds nothing: the entities are served by the generic entity API.
func (m *Module) RegisterRoutes(any) {}

// RegisterRetentionHooks contributes soft-deleted document cleanup to the
// platform retention job.
func (m *Module) RegisterRetentionHooks(deps pluginkit.RetentionDeps, register func(pluginkit.RetentionHook)) {
	days := deps.FileRetentionDays
	register(pluginkit.RetentionHook{
		Name: "files",
		Run: func(ctx context.Context, pool db.Pool) error {
			return PurgeDeletedDocuments(ctx, deps.EffectivePool(pool), days)
		},
	})
}
