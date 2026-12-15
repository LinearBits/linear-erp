package observability

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var pluginManifest = pluginkit.New("observability").
	Title("Observability").
	Description("Database performance and schema health endpoints for the platform observability UI.").
	Core().
	Requires(
		pluginkit.Capability(plugincaps.CapAuthorization),
	).
	Perm("system", "read").
	Routes("/observability").
	Build()

func (m *ObservabilityModule) Manifest() pluginkit.Manifest { return pluginManifest }

var _ pluginkit.Plugin = (*ObservabilityModule)(nil)
