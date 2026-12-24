// Package collaboration is tasks, task templates and record comments, served
// through the generic entity API, and the lookup of the company's members
// that mentions and task assignees are picked from.
package collaboration

import (
	"github.com/LinearBits/linear-erp/internal/modules/collaboration/service"
	"github.com/LinearBits/linear-erp/internal/modules/collaboration/types"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

type Module struct {
	pluginkit.NoOpMethods
	members *service.MemberDirectory
}

func init() {
	pluginkit.RegisterModule(collaborationManifest, func(deps pluginkit.ServiceDeps, container any) pluginkit.Module {
		_ = pluginkit.MustModuleServices(container, types.ModuleID)
		RegisterCRUDServices(deps)
		return &Module{members: service.NewMemberDirectory(deps)}
	})
}

// RegisterCRUDServices binds the collaboration entities' guarded CRUD services.
func RegisterCRUDServices(deps pluginkit.ServiceDeps) {
	if deps.EntityCRUD == nil {
		return
	}
	deps.EntityCRUD.Register(types.EntityTask, service.NewTaskService(deps))
	deps.EntityCRUD.Register(types.EntityTaskTemplate, service.NewTaskTemplateService(deps))
	deps.EntityCRUD.Register(types.EntityComment, service.NewCommentReadService(deps))
}

func (m *Module) Name() string { return types.ModuleID }

func (m *Module) RegisterFunctions(registry any) {
	service.RegisterFunctions(functions.MustRegistry(registry, types.ModuleID), m.members)
}

// RegisterRoutes adds nothing: the entities are served by the generic entity API.
func (m *Module) RegisterRoutes(any) {}
