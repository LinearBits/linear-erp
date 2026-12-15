package vendors

import (
	vendorstypes "github.com/LinearBits/linear-erp/internal/modules/vendors/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(vendorstypes.PluginSpec())
