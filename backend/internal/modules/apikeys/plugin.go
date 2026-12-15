package apikeys

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var apikeysManifest = pluginkit.New("apikeys").
	Title("API Keys").
	Description("Tenant API key issuance, rotation and revocation for programmatic access.").
	Core().
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	PermSet("apikey", "view", "create", "delete").
	Routes("/companies/{companyId}/api-keys").
	Build()

func (m *APIKeysModule) Manifest() pluginkit.Manifest { return apikeysManifest }

var _ pluginkit.Plugin = (*APIKeysModule)(nil)
