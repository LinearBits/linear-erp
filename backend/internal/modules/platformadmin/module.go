// Package platformadmin serves the cross-tenant operator functions behind the
// platform-admin pages. Every function is limited to platform operators.
package platformadmin

import (
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	appdb "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

func init() {
	pluginkit.RegisterModule(pluginManifest, func(deps pluginkit.ServiceDeps, _ any) pluginkit.Module {
		return &platformAdminModule{db: deps.DB, audit: deps.Audit, capabilities: deps.Registry,
			workspaces: workspacedata.New(deps.Config, deps.DB, deps.TxMgr)}
	})
}

type platformAdminModule struct {
	pluginkit.NoOpMethods
	db    appdb.Pool
	audit audit.Writer
	// capabilities resolves hr.accounts for the tenant list's employee counts.
	capabilities pluginkit.ServiceRegistry
	workspaces   *workspacedata.Service
}

func (m *platformAdminModule) Name() string { return "platformadmin" }

func (m *platformAdminModule) RegisterFunctions(registry any) {
	RegisterFunctions(functions.MustRegistry(registry, "platformadmin"), m.db, m.audit, m.capabilities, m.workspaces)
}

func (m *platformAdminModule) RegisterRoutes(any) {}
