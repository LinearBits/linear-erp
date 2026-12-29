package platformadmin

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var pluginManifest = pluginkit.New("platformadmin").
	Title("Platform Admin").
	Description("Cross-tenant operator functions: system health, background jobs, tenant counts, and tenant deletion, restore and erasure.").
	Core().
	// The tenant list's employee counts, when HR runs.
	Uses(pluginkit.Capability(plugincaps.CapHRAccounts)).
	Perm("platform_admin", "view", "admin").
	Functions("getSystemHealth", "getPlatformMetricsSummary", "getPlatformTenants", "getPlatformAuditLogs", "getPlatformAccessRows", "platformDeleteTenant", "platformSetTenantActive", "platformRunJob",
		"getPlatformDeletedWorkspaces", "getPlatformDeletedWorkspaceContents", "platformRestoreTenant", "platformHoldWorkspaceErasure").
	Build()

// Manifest satisfies pluginkit.Plugin.
func (m *platformAdminModule) Manifest() pluginkit.Manifest { return pluginManifest }

var _ pluginkit.Plugin = (*platformAdminModule)(nil)
