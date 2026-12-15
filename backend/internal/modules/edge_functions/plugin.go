package edge_functions

import (
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var pluginManifest = pluginkit.New("edge_functions").
	Title("Edge Functions").
	Description("Run custom serverless JS functions in the platform.").
	EnabledByDefault().
	MountAtRoot().
	CatalogStatus("production").
	Perm("serverlessfunction", "create", "read", "update", "delete", "list", "execute", "manage", "approve").
	EntityWithListPolicy("ServerlessFunction", "serverless_functions", pluginkit.FlagTenantScoped|pluginkit.FlagDefaultActive, []string{
		"name", "active",
	}, nil).
	Functions("edgeFunctionsInvoke").
	Build()

func (m *EdgeFunctionsModule) Manifest() pluginkit.Manifest { return pluginManifest }

var _ pluginkit.Plugin = (*EdgeFunctionsModule)(nil)
