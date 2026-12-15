package receiving

import (
	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(receivingtypes.PluginSpec())
