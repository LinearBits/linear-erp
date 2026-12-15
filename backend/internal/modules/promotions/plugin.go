package promotions

import (
	promotionstypes "github.com/LinearBits/linear-erp/internal/modules/promotions/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var pluginManifest = entityplugin.BuildPromotedManifest(promotionstypes.PluginSpec())

func (m *Module) Manifest() pluginkit.Manifest { return pluginManifest }

var _ pluginkit.Plugin = (*Module)(nil)
