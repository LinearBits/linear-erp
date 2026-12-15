package assets

import (
	assetstypes "github.com/LinearBits/linear-erp/internal/modules/assets/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(assetstypes.PluginSpec())
