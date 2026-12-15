package ai

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var aiManifest = pluginkit.New("ai").
	Title("AI Assistant").
	Description("Assistant chat and text and image generation for other modules, metered per workspace.").
	MountAtRoot().
	EnabledByDefault().
	CatalogStatus("production").
	Provides(pluginkit.Capability(plugincaps.CapAI)).
	Requires(pluginkit.Capability(plugincaps.CapAuthorization)).
	Routes("/ai").
	Build()

func (m *AIModule) Manifest() pluginkit.Manifest { return aiManifest }

var _ pluginkit.Plugin = (*AIModule)(nil)
