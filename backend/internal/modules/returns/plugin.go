package returns

import (
	returnstypes "github.com/LinearBits/linear-erp/internal/modules/returns/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
)

var pluginManifest = entityplugin.BuildPromotedManifest(returnstypes.PluginSpec())
